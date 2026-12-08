package core

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

type hongguoRecommendationQuery struct {
	Genre     string   `json:"genre"`
	Offset    int      `json:"offset"`
	SessionID string   `json:"sessionId"`
	Seen      []string `json:"seen"`
}

type hongguoRecommendationPage struct {
	Dramas     []Drama `json:"data"`
	NextOffset int     `json:"nextOffset"`
	SessionID  string  `json:"sessionId"`
	HasMore    bool    `json:"hasMore"`
	Saved      bool    `json:"saved"`
}

func (query hongguoRecommendationQuery) validate() error {
	known := false
	for _, genre := range hongguoAppGenres {
		known = known || query.Genre == genre.key
	}
	if !known || query.Offset < 0 || query.Offset > 1_000_000 || len(query.SessionID) > 4096 || strings.ContainsAny(query.SessionID, "\r\n\x00") || len(query.Seen) > 540 {
		return errors.New("推荐分类或分页参数无效，请重新获取")
	}
	for _, id := range query.Seen {
		if !hongguoNumericID.MatchString(strings.TrimPrefix(id, "hongguo:")) {
			return errors.New("推荐分页含无效剧集 ID")
		}
	}
	return nil
}

func (downloader *Downloader) fetchHongguoRecommendations(ctx context.Context, query hongguoRecommendationQuery) (hongguoRecommendationPage, error) {
	page := hongguoRecommendationPage{Dramas: []Drama{}}
	if err := query.validate(); err != nil {
		return page, err
	}
	scene, category := "", ""
	for _, genre := range hongguoAppGenres {
		if genre.key == query.Genre {
			scene, category = genre.scene, genre.name
		}
	}
	if query.Genre == "recommend" {
		category = "短剧"
	}
	seen := make(map[string]bool, len(query.Seen))
	filterIDs := make([]string, 0, len(query.Seen))
	for _, id := range query.Seen {
		id = strings.TrimPrefix(id, "hongguo:")
		if !seen[id] {
			filterIDs = append(filterIDs, id)
			seen[id] = true
		}
	}
	payload := map[string]any{
		"req_scene": scene, "offset": query.Offset, "limit": 18,
		"req_type": "only_content", "need_selector_panel": false, "client_req_type": 3,
		"session_id": query.SessionID, "filter_ids": strings.Join(filterIDs, ","),
		"select_items": map[string]any{
			"genre": hongguoGenreFilter(query.Genre), "sort": []string{}, "gender": []string{},
			"category_dim_theme": []string{}, "category_dim_role": []string{}, "category_dim_epoch": []string{},
			"online_time": []string{}, "creation_status": []string{},
		},
	}
	if query.Offset > 0 {
		payload["client_req_type"] = 2
	}
	result, err := downloader.hongguoAppRequest(ctx, http.MethodPost, "/reading/distribution/category/landpage/v1/", nil, payload)
	if err != nil {
		return page, err
	}
	responseData := nestedMap(result, "data")
	data := responseData
	if cellView := nestedMap(responseData, "cell_view"); len(cellView) > 0 {
		data = cellView
	}
	rows, valid := data["video_data"].([]any)
	if !valid {
		if cells, ok := data["cell_data"].([]any); ok {
			rows = hongguoRecommendationCellVideos(cells)
			valid = true
		}
	}
	if !valid {
		return page, errors.New("红果推荐数据格式异常，已保留上次位置")
	}
	hasMore, paginationOK := data["has_more"].(bool)
	if !paginationOK {
		hasMore, paginationOK = responseData["has_more"].(bool)
	}
	nextText := mapString(data, "next_offset")
	if nextText == "" {
		nextText = mapString(responseData, "next_offset")
	}
	next, parseErr := strconv.Atoi(nextText)
	if !paginationOK || hasMore && parseErr != nil {
		return page, errors.New("红果推荐数据格式异常，已保留上次位置")
	}
	validRows := 0
	for _, row := range rows {
		drama := hongguoRecommendationDrama(row, category, 0)
		if drama.ID != "" {
			drama.SourceVideoID = mapString(asMap(row), "vid", "video_id", "videoId")
			if !hongguoNumericID.MatchString(drama.SourceVideoID) {
				drama.SourceVideoID = hongguoRecommendationVideoID(row, 0)
			}
			validRows++
		}
		id := strings.TrimPrefix(drama.ID, "hongguo:")
		if drama.ID == "" || seen[id] {
			continue
		}
		seen[id] = true
		page.Dramas = append(page.Dramas, drama)
	}
	if len(rows) > 0 && validRows == 0 {
		return hongguoRecommendationPage{}, errors.New("红果推荐未返回可识别的剧集")
	}
	if hasMore && (next <= query.Offset || next > 1_000_000 || len(page.Dramas) == 0) {
		return hongguoRecommendationPage{}, errors.New("红果推荐分页未前进，可重试或重新获取")
	}
	page.NextOffset, page.HasMore, page.SessionID = next, hasMore, firstNonEmpty(mapString(data, "session_id"), mapString(responseData, "session_id"))
	if !hasMore && (next < query.Offset || next > 1_000_000) {
		page.NextOffset = query.Offset
	}
	if len(page.SessionID) > 4096 || strings.ContainsAny(page.SessionID, "\r\n\x00") {
		return hongguoRecommendationPage{}, errors.New("红果推荐分页标记无效")
	}
	return page, ctx.Err()
}

func asMap(value any) map[string]any {
	row, _ := value.(map[string]any)
	return row
}

func hongguoRecommendationVideoID(value any, depth int) string {
	if depth > 5 {
		return ""
	}
	row, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	if id := mapString(row, "vid", "video_id", "videoId", "item_id", "itemId"); hongguoNumericID.MatchString(id) {
		return id
	}
	for _, key := range []string{"series", "feed_item", "feedItem", "video", "video_data", "video_list", "cell_data", "videos", "data"} {
		for _, child := range anyList(row[key]) {
			if id := hongguoRecommendationVideoID(child, depth+1); id != "" {
				return id
			}
		}
		if id := hongguoRecommendationVideoID(row[key], depth+1); id != "" {
			return id
		}
	}
	return ""
}

func hongguoRecommendationCellVideos(cells []any) []any {
	var videos []any
	for _, value := range cells {
		cell, ok := value.(map[string]any)
		if !ok {
			continue
		}
		videos = append(videos, anyList(cell["videos"])...)
	}
	return videos
}

func hongguoRecommendationDrama(value any, category string, depth int) Drama {
	if depth > 5 {
		return Drama{}
	}
	row, ok := value.(map[string]any)
	if !ok {
		return Drama{}
	}
	if series, ok := row["series"].(map[string]any); ok {
		if drama := hongguoDramaFromAny(series, category); drama.ID != "" {
			return drama
		}
	}
	if drama := hongguoDramaFromAny(row, category); drama.ID != "" {
		return drama
	}
	for _, key := range []string{"series", "feed_item", "feedItem", "video", "video_data", "series_info", "book_data", "book_info", "cell_data", "cell_view", "item_data", "data"} {
		child, ok := row[key]
		if !ok {
			continue
		}
		if nested, ok := child.(map[string]any); ok {
			merged := make(map[string]any, len(row)+len(nested))
			for name, field := range row {
				merged[name] = field
			}
			for name, field := range nested {
				merged[name] = field
			}
			if drama := hongguoDramaFromAny(merged, category); drama.ID != "" {
				return drama
			}
		}
		if drama := hongguoRecommendationDrama(child, category, depth+1); drama.ID != "" {
			return drama
		}
	}
	return Drama{}
}
