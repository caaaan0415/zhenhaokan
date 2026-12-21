package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type hongguoDetailEntry struct {
	Drama     Drama
	Chapters  []Chapter
	ExpiresAt time.Time
}

type hongguoDetailCall struct {
	done  chan struct{}
	entry hongguoDetailEntry
	err   error
}

func (downloader *Downloader) hongguoAppDetail(ctx context.Context, seriesID string) (hongguoDetailEntry, error) {
	if !hongguoNumericID.MatchString(seriesID) {
		return hongguoDetailEntry{}, errors.New("红果剧集 ID 无效")
	}
	client := downloader.hongguoClient()
	client.mu.Lock()
	if cached, found := client.details[seriesID]; found && time.Now().Before(cached.ExpiresAt) {
		client.mu.Unlock()
		return cached, nil
	}
	if pending := client.pending[seriesID]; pending != nil {
		client.mu.Unlock()
		select {
		case <-ctx.Done():
			return hongguoDetailEntry{}, ctx.Err()
		case <-pending.done:
			if (errors.Is(pending.err, context.Canceled) || errors.Is(pending.err, context.DeadlineExceeded)) && ctx.Err() == nil {
				return downloader.hongguoAppDetail(ctx, seriesID)
			}
			return pending.entry, pending.err
		}
	}
	pending := &hongguoDetailCall{done: make(chan struct{})}
	client.pending[seriesID] = pending
	client.mu.Unlock()
	result, err := downloader.hongguoAppRequest(ctx, http.MethodPost, "/novel/player/video_detail/v1/", nil, map[string]any{"series_id": seriesID})
	var entry hongguoDetailEntry
	if err == nil {
		detail := nestedMap(result, "data", "video_data")
		contentType := mapString(detail, "content_type")
		if contentType != "" {
			downloader.noteHongguoContentType(seriesID, contentType)
		}
		if contentType == hongguoContentTypeAlbum {
			entry, err = downloader.hongguoAlbumEntry(ctx, detail, seriesID)
		} else {
			entry, err = parseHongguoAppDetail(result, seriesID)
		}
	}
	client.mu.Lock()
	if err == nil {
		if len(client.details) >= 128 {
			client.details = map[string]hongguoDetailEntry{}
		}
		entry.ExpiresAt = time.Now().Add(5 * time.Minute)
		client.details[seriesID] = entry
	}
	pending.entry, pending.err = entry, err
	delete(client.pending, seriesID)
	close(pending.done)
	client.mu.Unlock()
	return entry, err
}

func parseHongguoAppDetail(result map[string]any, seriesID string) (hongguoDetailEntry, error) {
	detail := nestedMap(result, "data", "video_data")
	returnedID := mapString(detail, "series_id_str", "series_id")
	if returnedID != seriesID {
		return hongguoDetailEntry{}, errors.New("红果 App 未返回所请求的剧集")
	}
	entry := hongguoDetailEntry{Drama: hongguoDramaFromAny(detail, "短剧")}
	seen := map[string]bool{}
	episodes := map[int]bool{}
	for _, row := range anyList(detail["video_list"]) {
		video, _ := row.(map[string]any)
		videoID := mapString(video, "vid")
		index, err := strconv.Atoi(mapString(video, "vid_index"))
		if err != nil || index < 1 || !hongguoNumericID.MatchString(videoID) {
			return entry, errors.New("红果 App 分集编号或视频 ID 无效")
		}
		if identifier := mapString(video, "series_id"); identifier != "" && identifier != seriesID {
			return entry, errors.New("红果 App 返回了其他剧集的分集")
		}
		if seen[videoID] || episodes[index] {
			return entry, errors.New("红果 App 返回了重复分集")
		}
		seen[videoID], episodes[index] = true, true
		entry.Chapters = append(entry.Chapters, Chapter{
			ID: providerChapterID(sourceHongguo, seriesID, videoID), Source: sourceHongguo,
			Title: fmt.Sprintf("第%d集", index), VideoURL: "hongguo-cenc://" + videoID, CurrentEpisode: rawEpisode(index),
		})
	}
	sort.Slice(entry.Chapters, func(left, right int) bool {
		leftIndex, _ := strconv.Atoi(entry.Chapters[left].EpisodeString(left + 1))
		rightIndex, _ := strconv.Atoi(entry.Chapters[right].EpisodeString(right + 1))
		return leftIndex < rightIndex
	})
	total, _ := strconv.Atoi(mapString(detail, "episode_cnt"))
	if len(entry.Chapters) == 0 || total > len(entry.Chapters) {
		return entry, errors.New("红果 App 未返回完整分集，已尝试其他详情入口")
	}
	for index, chapter := range entry.Chapters {
		if chapter.EpisodeString(index+1) != strconv.Itoa(index+1) {
			return entry, errors.New("红果 App 分集列表不连续")
		}
	}
	return entry, nil
}

// hongguoAlbumEntry 读取合集（content_type 1003）：video_detail 对合集只回
// 全 0 集，分集要从 album_detail 拿；每一集是单条 PUGC 视频（content_type
// 1001），用视频自己的 series_id 播放。
func (downloader *Downloader) hongguoAlbumEntry(ctx context.Context, detail map[string]any, seriesID string) (hongguoDetailEntry, error) {
	if returnedID := mapString(detail, "series_id_str", "series_id"); returnedID != "" && returnedID != seriesID {
		return hongguoDetailEntry{}, errors.New("红果 App 未返回所请求的合集")
	}
	result, err := downloader.hongguoAppRequest(ctx, http.MethodPost, "/novel/player/album_detail/v1/", nil, map[string]any{
		"album_id":               seriesID,
		"biz_param":              map[string]any{"video_platform": 3},
		"need_video_detail_info": true,
		"series_ids":             []int64{},
	})
	if err != nil {
		return hongguoDetailEntry{}, err
	}
	album, err := hongguoAlbumData(nestedMap(result, "data")["album_data"])
	if err != nil {
		return hongguoDetailEntry{}, err
	}
	entry := hongguoDetailEntry{Drama: hongguoDramaFromAny(detail, "短剧")}
	if entry.Drama.ID == "" {
		return hongguoDetailEntry{}, errors.New("红果 App 未返回所请求的合集")
	}
	total, _ := strconv.Atoi(mapString(album, "episode_cnt"))
	if total <= 0 {
		total = len(anyList(album["video_detail_list"]))
	}
	if total > 0 {
		entry.Drama.TotalEpisode = strconv.Itoa(total)
		entry.Drama.EpisodeCount = strconv.Itoa(total)
		if mapString(album, "series_status") == "1" {
			entry.Drama.Remark = "全" + strconv.Itoa(total) + "集"
			entry.Drama.ReleaseStatus = "finished"
		} else {
			entry.Drama.Remark = "更新至" + strconv.Itoa(total) + "集"
			entry.Drama.ReleaseStatus = "ongoing"
		}
	}
	seen := map[string]bool{}
	for _, row := range anyList(album["video_detail_list"]) {
		video, _ := row.(map[string]any)
		episodeID := mapString(video, "series_id_str", "series_id")
		if !hongguoNumericID.MatchString(episodeID) {
			continue
		}
		if contentType := mapString(video, "content_type"); contentType != "" {
			downloader.noteHongguoContentType(episodeID, contentType)
		}
		if seen[episodeID] {
			continue
		}
		seen[episodeID] = true
		number := len(entry.Chapters) + 1
		if rows := anyList(video["video_list"]); len(rows) > 0 {
			first, _ := rows[0].(map[string]any)
			if index, indexErr := strconv.Atoi(mapString(first, "vid_index")); indexErr == nil && index > 0 {
				number = index
			}
		}
		entry.Chapters = append(entry.Chapters, Chapter{
			ID: providerChapterID(sourceHongguo, seriesID, episodeID), Source: sourceHongguo,
			Title: fmt.Sprintf("第%d集", number), VideoURL: "hongguo-cenc://" + episodeID, CurrentEpisode: rawEpisode(number),
		})
	}
	sort.Slice(entry.Chapters, func(left, right int) bool {
		leftIndex, _ := strconv.Atoi(entry.Chapters[left].EpisodeString(left + 1))
		rightIndex, _ := strconv.Atoi(entry.Chapters[right].EpisodeString(right + 1))
		return leftIndex < rightIndex
	})
	if len(entry.Chapters) == 0 {
		return hongguoDetailEntry{}, errors.New("红果合集没有可播放的视频")
	}
	return entry, nil
}

func hongguoAlbumData(raw any) (map[string]any, error) {
	switch value := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || trimmed == "null" {
			return nil, errors.New("红果合集详情未返回合集数据")
		}
		var album map[string]any
		decoder := json.NewDecoder(strings.NewReader(trimmed))
		decoder.UseNumber()
		if err := decoder.Decode(&album); err != nil || album == nil {
			return nil, errors.New("红果合集详情数据格式异常")
		}
		return album, nil
	case map[string]any:
		if len(value) == 0 {
			return nil, errors.New("红果合集详情未返回合集数据")
		}
		return value, nil
	default:
		return nil, errors.New("红果合集详情未返回合集数据")
	}
}

func (downloader *Downloader) hongguoFirstEpisodeVideoID(ctx context.Context, seriesID string) (string, error) {
	if !hongguoNumericID.MatchString(seriesID) {
		return "", errors.New("点赞需要这一集的视频编号")
	}
	result, err := downloader.hongguoAppRequest(ctx, http.MethodPost, "/novel/player/video_detail/v1/", nil, map[string]any{"series_id": seriesID})
	if err != nil {
		return "", err
	}
	detail := nestedMap(result, "data", "video_data")
	if len(anyList(detail["video_list"])) == 0 {
		if alt := nestedMap(result, "data"); len(anyList(alt["video_list"])) > 0 {
			detail = alt
		}
	}
	if id := hongguoLowestVideoID(detail); id != "" {
		return id, nil
	}
	return "", errors.New("点赞需要当前这一集的视频编号")
}

func hongguoLowestVideoID(detail map[string]any) string {
	bestIndex := 0
	bestID := ""
	for _, row := range anyList(detail["video_list"]) {
		video, _ := row.(map[string]any)
		videoID := mapString(video, "vid", "video_id", "videoId")
		index, err := strconv.Atoi(mapString(video, "vid_index"))
		if err != nil || !hongguoNumericID.MatchString(videoID) {
			continue
		}
		if bestID == "" || index < bestIndex {
			bestIndex = index
			bestID = videoID
		}
	}
	return bestID
}

func (downloader *Downloader) hongguoCachedDrama(drama Drama) Drama {
	source, seriesID, valid := splitProviderDramaID(drama.ID)
	if !valid || source != sourceHongguo {
		return drama
	}
	client := downloader.hongguoClient()
	client.mu.Lock()
	defer client.mu.Unlock()
	if cached, found := client.details[seriesID]; found && time.Now().Before(cached.ExpiresAt) {
		return mergeDramaMetadata(cached.Drama, drama)
	}
	return drama
}
