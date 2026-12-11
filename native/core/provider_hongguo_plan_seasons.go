package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const hongguoPlanPath = "/reading/bookapi/plan/v"

type seasonPick struct {
	number   int
	unit     string
	playable bool
	drama    Drama
}

var (
	errHongguoPlanSeasons        = errors.New("红果系列剧响应无效")
	errHongguoPlanSeasonConflict = errors.New("红果系列剧季号冲突")
)

type hongguoPlanRow struct {
	id       string
	title    string
	cover    string
	number   int
	unit     string
	episodes int
	playable bool
}

func hongguoPlanSeasonQuery(seriesID, from string) url.Values {
	return url.Values{
		"scene": {"10"}, "from": {from}, "offset": {"0"}, "limit": {"0"},
		"total_chapter_num": {"0"}, "current_chapter_num": {"0"}, "post_id": {"0"},
		"is_horizontal_screen": {"false"}, "bookstore_tab": {"0"}, "bookstore_tab_type": {"0"},
		"book_id": {seriesID}, "filter_ids": {seriesID},
	}
}

func parseHongguoPlanSeasonRows(payload map[string]any) ([]hongguoPlanRow, error) {
	if payload == nil || mapString(payload, "code", "Code", "status_code") != "0" {
		return nil, errHongguoPlanSeasons
	}
	blocks, ok := payload["data"].([]any)
	if !ok {
		return nil, errHongguoPlanSeasons
	}
	rows := make([]hongguoPlanRow, 0)
	seenID := map[string]int{}
	seenNumber := map[int]string{}
	for _, block := range blocks {
		object, ok := block.(map[string]any)
		if !ok {
			return nil, errHongguoPlanSeasons
		}
		videos, exists := object["video_data"]
		if !exists || videos == nil {
			continue
		}
		list, ok := videos.([]any)
		if !ok {
			return nil, errHongguoPlanSeasons
		}
		for _, video := range list {
			row, ok, err := hongguoPlanRowFromVideo(video)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			if previous, exists := seenID[row.id]; exists {
				if rows[previous].number != row.number || rows[previous].unit != row.unit {
					return nil, errHongguoPlanSeasonConflict
				}
				continue
			}
			if other := seenNumber[row.number]; other != "" && other != row.id {
				return nil, errHongguoPlanSeasonConflict
			}
			seenID[row.id] = len(rows)
			seenNumber[row.number] = row.id
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func hongguoPlanRowFromVideo(video any) (hongguoPlanRow, bool, error) {
	object, ok := video.(map[string]any)
	if !ok {
		return hongguoPlanRow{}, false, errHongguoPlanSeasons
	}
	id := mapString(object, "series_id_str", "series_id")
	title := strings.TrimSpace(mapString(object, "series_title", "series_name", "title"))
	if !hongguoNumericID.MatchString(id) || id == "0" || title == "" {
		return hongguoPlanRow{}, false, nil
	}
	number, unit, err := hongguoPlanSeasonNumber(object)
	if err != nil || number < 1 {
		return hongguoPlanRow{}, false, err
	}
	episodes, _ := strconv.Atoi(mapString(object, "episode_cnt"))
	vid := mapString(object, "first_vid", "vid", "video_id")
	_, upcoming := object["subscribe_item"].(map[string]any)
	playable := !upcoming && !hongguoPlanDisabled(object["disable_play"]) && episodes > 0 && hongguoNumericID.MatchString(vid) && vid != "0"
	return hongguoPlanRow{
		id: id, title: title, cover: mapString(object, "series_cover", "cover"),
		number: number, unit: unit, episodes: episodes, playable: playable,
	}, true, nil
}

func hongguoPlanSeasonNumber(object map[string]any) (int, string, error) {
	number, unit := 0, ""
	for _, item := range anyList(object["secondary_info_list"]) {
		text := ""
		switch typed := item.(type) {
		case map[string]any:
			text = mapString(typed, "content")
		case string:
			text = typed
		}
		_, labelNumber, labelUnit, _ := hongguoSearchSeason("剧" + strings.TrimSpace(text))
		if labelNumber < 1 || (labelUnit != "季" && labelUnit != "部") {
			continue
		}
		number, unit = labelNumber, labelUnit
		break
	}
	index, _ := strconv.Atoi(mapString(object, "season_index"))
	if index < 0 || index > hongguoSearchSeasonLimit {
		index = 0
	}
	if number > 0 && index > 0 && number != index {
		return 0, "", errHongguoPlanSeasonConflict
	}
	if number < 1 && index > 0 {
		number, unit = index, "季"
	}
	if number > hongguoSearchSeasonLimit {
		return 0, "", nil
	}
	return number, unit, nil
}

func hongguoPlanDisabled(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return typed == "true" || typed == "1"
	case json.Number:
		return typed.String() == "1"
	default:
		return false
	}
}

func hongguoPlanHasCurrent(rows []hongguoPlanRow, seriesID string) bool {
	for _, row := range rows {
		if row.id == seriesID && row.number > 0 {
			return true
		}
	}
	return false
}

func hongguoPlanSiblingID(rows []hongguoPlanRow, seriesID string) string {
	for _, row := range rows {
		if row.id != seriesID && hongguoNumericID.MatchString(row.id) && row.id != "0" {
			return row.id
		}
	}
	return ""
}

func hongguoMergePlanSeasons(currentID, currentTitle string, primary, reciprocal []hongguoPlanRow) ([]seasonPick, error) {
	currentID = strings.TrimSpace(currentID)
	if !hongguoNumericID.MatchString(currentID) || currentID == "0" {
		return nil, nil
	}
	rows := append([]hongguoPlanRow{}, primary...)
	byID := map[string]int{}
	for index, row := range rows {
		byID[row.id] = index
	}
	if _, exists := byID[currentID]; !exists {
		for _, row := range reciprocal {
			if row.id != currentID || row.number < 1 {
				continue
			}
			rows = append(rows, row)
			byID[currentID] = len(rows) - 1
			break
		}
	}
	index, exists := byID[currentID]
	if !exists || rows[index].number < 1 {
		return nil, nil
	}
	rows[index].playable = true
	current := rows[index]
	if strings.TrimSpace(current.title) == "" || current.title == "短剧" {
		title := strings.TrimSpace(currentTitle)
		if title == "" || title == "短剧" {
			title = "第" + strconv.Itoa(current.number) + current.unit
		}
		current.title = title
		rows[index] = current
	}
	kept := make([]hongguoPlanRow, 0, len(rows))
	seenNumber := map[int]string{}
	for _, row := range rows {
		if row.number < 1 || row.unit != current.unit {
			continue
		}
		if other := seenNumber[row.number]; other != "" && other != row.id {
			return nil, errHongguoPlanSeasonConflict
		}
		if _, exists := seenNumber[row.number]; exists {
			continue
		}
		seenNumber[row.number] = row.id
		kept = append(kept, row)
	}
	if len(kept) < 2 || seenNumber[current.number] != currentID {
		return nil, nil
	}
	picks := make([]seasonPick, 0, len(kept))
	for _, row := range kept {
		count := ""
		if row.episodes > 0 {
			count = strconv.Itoa(row.episodes)
		}
		picks = append(picks, seasonPick{
			number: row.number, unit: row.unit, playable: row.playable,
			drama: Drama{
				ID: providerDramaID(sourceHongguo, row.id), Source: sourceHongguo, SourceID: row.id,
				Title: row.title, Name: row.title, Cover: row.cover, CoverURL: row.cover,
				TotalEpisode: count, EpisodeCount: count, ChannelName: "红果",
			},
		})
	}
	sortSeasonPicks(picks)
	return picks, nil
}

func sortSeasonPicks(picks []seasonPick) {
	for left := 1; left < len(picks); left++ {
		item := picks[left]
		right := left
		for right > 0 && picks[right-1].number > item.number {
			picks[right] = picks[right-1]
			right--
		}
		picks[right] = item
	}
}

func (downloader *Downloader) fetchHongguoPlanSeasonRows(ctx context.Context, seriesID, from string) ([]hongguoPlanRow, error) {
	payload, err := downloader.hongguoPlanSeasonRequest(ctx, hongguoPlanSeasonQuery(seriesID, from))
	if err != nil {
		return nil, err
	}
	return parseHongguoPlanSeasonRows(payload)
}

func (downloader *Downloader) hongguoPlanSeasonRequest(ctx context.Context, query url.Values) (map[string]any, error) {
	client := downloader.hongguoClient()
	deviceID, installID, ready := client.device()
	if !ready || deviceID == "" || installID == "" {
		return nil, errors.New("红果系列列表暂不可用")
	}
	values := hongguoAppQuery(deviceID, installID)
	for key, items := range query {
		values[key] = append([]string(nil), items...)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(hongguoAppBaseURL, "/")+hongguoPlanPath, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", hongguoAppUserAgent)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-XS-From-Web", "0")
	request.Header.Set("Sdk-Version", "2")
	response, err := downloader.doPreparedCatalogRequest(request, 8*time.Second, func(prepared *http.Request) {
		now := time.Now()
		values.Set("_rticket", strconv.FormatInt(now.UnixMilli(), 10))
		raw := values.Encode() + "&ts=" + strconv.FormatUint(uint64(now.Unix()), 10)
		prepared.URL.RawQuery = raw
		signHongguoRegisteredRequest(prepared, nil, now)
	})
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	content, readErr := io.ReadAll(io.LimitReader(response.Body, providerMaxBodyBytes+1))
	if readErr != nil {
		return nil, readErr
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("红果系列接口 HTTP %d", response.StatusCode)
	}
	if len(content) == 0 {
		return nil, errors.New("红果系列接口返回空包")
	}
	if len(content) > providerMaxBodyBytes {
		return nil, errors.New("红果系列接口未返回有效数据")
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil || result == nil {
		return nil, errors.New("红果系列接口返回格式异常")
	}
	code := firstNonEmpty(mapString(result, "code", "Code", "status_code"), mapString(nestedMap(result, "BaseResp"), "StatusCode"))
	if code != "" && code != "0" {
		return nil, fmt.Errorf("红果系列接口暂不可用（%s）", truncate(code, 20))
	}
	return result, nil
}

func (downloader *Downloader) hongguoSeasonRoster(ctx context.Context, seriesID, title string) ([]seasonPick, error) {
	seriesID = strings.TrimSpace(seriesID)
	if !hongguoNumericID.MatchString(seriesID) || seriesID == "0" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	primary, err := downloader.fetchHongguoPlanSeasonRows(ctx, seriesID, "single_col_same_ip_series")
	if err != nil {
		return nil, err
	}
	var reciprocal []hongguoPlanRow
	if !hongguoPlanHasCurrent(primary, seriesID) {
		if sibling := hongguoPlanSiblingID(primary, seriesID); sibling != "" {
			reciprocal, err = downloader.fetchHongguoPlanSeasonRows(ctx, sibling, "series_short_play_info")
			if err != nil {
				return nil, err
			}
		}
	}
	return hongguoMergePlanSeasons(seriesID, title, primary, reciprocal)
}
