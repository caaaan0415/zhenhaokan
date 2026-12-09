package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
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
	if query.Genre == "recommend" {
		return downloader.fetchHongguoBookmall(ctx, query)
	}
	scene, category := "", ""
	for _, genre := range hongguoAppGenres {
		if genre.key == query.Genre {
			scene, category = genre.scene, genre.name
		}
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

const hongguoBookmallDefaultCell = "7294257141911650341"

func (downloader *Downloader) fetchHongguoBookmall(ctx context.Context, query hongguoRecommendationQuery) (hongguoRecommendationPage, error) {
	page := hongguoRecommendationPage{Dramas: []Drama{}}
	tab, err := downloader.hongguoAppRequest(ctx, http.MethodGet, hongguoPersonalPath, hongguoBookmallTabQuery(query), nil)
	if err != nil {
		return page, err
	}
	cellID, planID, tabType := hongguoBookmallCell(tab)
	feed, err := downloader.hongguoAppRequest(ctx, http.MethodGet, hongguoBookmallCellPath, hongguoBookmallCellQuery(cellID, planID, tabType, query), nil)
	if err != nil {
		return page, err
	}
	return hongguoBookmallPage(feed, query)
}

func hongguoBookmallTabQuery(query hongguoRecommendationQuery) url.Values {
	return url.Values{
		"bottom_tab_type": {"7"}, "landing_bottom_tab_type": {"7"}, "need_personal_recommend": {"1"},
		"device_level": {"3"}, "screen_width_px": {"1078"}, "is_horizontal_screen": {"false"},
		"disable_digg_stat": {"false"}, "stream_count": {`[{"scene":"1","StreamCount":1,"StreamType":"1"}]`},
		"auth_aweme": {"true"}, "auth_backward": {"true"}, "has_video_cache": {"false"},
		"last_tab_type": {"0"}, "last_tab_index": {"0"}, "tab_index": {"0"}, "req_rank_category_id": {"0"},
		"video_type_preferences_str": {"[]"}, "tab_type": {"16"},
		"offset": {strconv.Itoa(query.Offset)}, "session_id": {query.SessionID}, "client_req_type": {"4"},
	}
}

func hongguoBookmallCellQuery(cellID, planID, tabType string, query hongguoRecommendationQuery) url.Values {
	if !hongguoNumericID.MatchString(cellID) {
		cellID = hongguoBookmallDefaultCell
	}
	if planID == "" {
		planID = "0"
	}
	if tabType == "" {
		tabType = "16"
	}
	return url.Values{
		"bottom_tab_type": {"7"}, "client_req_type": {"2"}, "client_template": {"7"},
		"change_type": {"0"}, "category_id": {"0"}, "cell_sub_id": {"0"}, "limit": {"0"},
		"need_personal_recommend": {"1"}, "video_type_preferences_str": {"[]"},
		"cell_id": {cellID}, "plan_id": {planID}, "tab_type": {tabType},
		"offset": {strconv.Itoa(query.Offset)}, "session_id": {query.SessionID},
	}
}

func hongguoBookmallCell(result map[string]any) (cellID, planID, tabType string) {
	cellID, planID, tabType = hongguoBookmallDefaultCell, "0", "16"
	data := nestedMap(result, "data")
	if len(data) == 0 {
		data = result
	}
	tabs := anyList(data["tab_item"])
	if len(tabs) == 0 {
		tabs = anyList(result["tab_item"])
	}
	chosen := map[string]any{}
	for _, item := range tabs {
		tab, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if len(chosen) == 0 {
			chosen = tab
		}
		if mapString(tab, "tab_type") == "16" {
			chosen = tab
			break
		}
	}
	if len(chosen) == 0 {
		return
	}
	if id, plan := hongguoBookmallIDs(chosen); hongguoNumericID.MatchString(id) {
		cellID = id
		if plan != "" {
			planID = plan
		}
	}
	if kind := mapString(chosen, "tab_type"); kind != "" {
		tabType = kind
	}
	return
}

func hongguoBookmallIDs(tab map[string]any) (string, string) {
	cellID := mapString(tab, "cell_id")
	planID := mapString(tab, "plan_id")
	if hongguoNumericID.MatchString(cellID) {
		return cellID, planID
	}
	for _, row := range anyList(tab["cell_data"]) {
		cell, _ := row.(map[string]any)
		if id := mapString(cell, "cell_id"); hongguoNumericID.MatchString(id) {
			return id, firstNonEmpty(planID, mapString(cell, "plan_id"))
		}
	}
	if cell := nestedMap(tab, "cell_view"); len(cell) > 0 {
		if id := mapString(cell, "cell_id"); hongguoNumericID.MatchString(id) {
			return id, firstNonEmpty(planID, mapString(cell, "plan_id"))
		}
	}
	return "", planID
}

func hongguoBookmallPage(result map[string]any, query hongguoRecommendationQuery) (hongguoRecommendationPage, error) {
	page := hongguoRecommendationPage{Dramas: []Drama{}}
	data := nestedMap(result, "data")
	if len(data) == 0 {
		data = result
	}
	rows := hongguoBookmallRows(data)
	if len(rows) == 0 {
		rows = hongguoBookmallRows(result)
	}
	seen := map[string]bool{}
	for _, id := range query.Seen {
		seen[strings.TrimPrefix(id, "hongguo:")] = true
	}
	for _, row := range rows {
		item, ok := row.(map[string]any)
		if !ok {
			continue
		}
		drama := hongguoBookmallDrama(item)
		id := strings.TrimPrefix(drama.ID, "hongguo:")
		if drama.ID == "" || seen[id] {
			continue
		}
		seen[id] = true
		page.Dramas = append(page.Dramas, drama)
	}
	if len(page.Dramas) == 0 {
		return page, errors.New("红果书城推荐没有返回剧集")
	}
	hasMore := hongguoBookmallMore(data)
	if !hasMore {
		hasMore = hongguoBookmallMore(result)
	}
	nextText := firstNonEmpty(mapString(data, "next_offset"), mapString(result, "next_offset"))
	next, err := strconv.Atoi(nextText)
	if nextText == "" || err != nil {
		if hasMore {
			next = query.Offset + len(rows)
			if next <= query.Offset {
				next = query.Offset + len(page.Dramas)
			}
		} else {
			next = query.Offset
		}
	}
	if hasMore && (next <= query.Offset || next > 1_000_000) {
		return hongguoRecommendationPage{}, errors.New("红果书城推荐分页未前进，可重试或重新获取")
	}
	session := firstNonEmpty(mapString(data, "session_id"), mapString(result, "session_id"))
	if len(session) > 4096 || strings.ContainsAny(session, "\r\n\x00") {
		return hongguoRecommendationPage{}, errors.New("红果书城推荐分页标记无效")
	}
	page.NextOffset, page.HasMore, page.SessionID = next, hasMore, session
	return page, nil
}

func hongguoBookmallMore(data map[string]any) bool {
	if data == nil {
		return false
	}
	switch value := data["has_more"].(type) {
	case bool:
		return value
	case string:
		return value == "true" || value == "1"
	case json.Number:
		return value.String() != "0" && value.String() != ""
	default:
		return false
	}
}

func hongguoBookmallRows(data map[string]any) []any {
	if len(data) == 0 {
		return nil
	}
	if view, ok := data["cell_view"].(map[string]any); ok {
		if rows := hongguoBookmallRows(view); len(rows) > 0 {
			return rows
		}
	}
	if cells := anyList(data["cell_data"]); len(cells) > 0 {
		var rows []any
		for _, cell := range cells {
			item, ok := cell.(map[string]any)
			if !ok {
				continue
			}
			rows = append(rows, hongguoBookmallCellRows(item)...)
		}
		if len(rows) > 0 {
			return rows
		}
	}
	return hongguoBookmallCellRows(data)
}

func hongguoBookmallCellRows(cell map[string]any) []any {
	if videos := anyList(cell["videos"]); len(videos) > 0 {
		return videos
	}
	var rows []any
	for _, item := range anyList(cell["video_data"]) {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		rows = append(rows, hongguoBookmallFlattenVideo(row))
	}
	if len(rows) > 0 {
		return rows
	}
	if detail, ok := cell["video_detail"].(map[string]any); ok && hongguoBookmallSeriesID(detail) != "" {
		return []any{hongguoBookmallFlattenVideo(cell)}
	}
	for _, item := range anyList(cell["video_list"]) {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		flat := hongguoBookmallFlattenVideo(row)
		if hongguoBookmallSeriesID(flat) != "" {
			rows = append(rows, flat)
		}
	}
	return rows
}

func hongguoBookmallFlattenVideo(row map[string]any) map[string]any {
	out := make(map[string]any, len(row)+4)
	for key, value := range row {
		out[key] = value
	}
	if detail, ok := row["video_detail"].(map[string]any); ok {
		for key, value := range detail {
			if _, exists := out[key]; !exists {
				out[key] = value
			}
		}
	}
	if mapString(out, "series_id") == "" {
		if id := hongguoBookmallSeriesID(out); id != "" {
			out["series_id"] = id
		}
	}
	return out
}

func hongguoBookmallSeriesID(row map[string]any) string {
	id := mapString(row, "series_id", "series_id_str")
	if hongguoNumericID.MatchString(id) {
		return id
	}
	return ""
}

func hongguoBookmallDrama(row map[string]any) Drama {
	shaped := hongguoBookmallShape(row)
	drama := hongguoRecommendationDrama(shaped, "短剧", 0)
	if drama.ID == "" || drama.Title == "" || drama.Title == drama.SourceID {
		return Drama{}
	}
	drama.SourceVideoID = hongguoBookmallVideoID(row)
	if drama.SourceVideoID == "" {
		drama.SourceVideoID = hongguoBookmallVideoID(shaped)
	}
	return drama
}

func hongguoBookmallShape(row map[string]any) map[string]any {
	out := make(map[string]any, len(row)+4)
	for key, value := range row {
		out[key] = value
	}
	for _, key := range []string{"series", "book_info", "video_data", "video_detail", "feed_item", "feedItem"} {
		nested, ok := row[key].(map[string]any)
		if !ok {
			continue
		}
		for name, value := range nested {
			if _, exists := out[name]; !exists {
				out[name] = value
			}
		}
		if mapString(out, "series_id", "series_id_str") == "" {
			if id := mapString(nested, "series_id", "series_id_str", "book_id", "id"); hongguoNumericID.MatchString(id) {
				out["series_id"] = id
			}
		}
	}
	if !hongguoNumericID.MatchString(mapString(out, "series_id", "series_id_str")) {
		if id := mapString(out, "book_id", "series_id"); hongguoNumericID.MatchString(id) {
			out["series_id"] = id
		}
	}
	if mapString(out, "title", "series_title", "series_name", "name") == "" {
		if title := mapString(out, "show_name"); title != "" {
			out["title"] = title
		}
	}
	if mapString(out, "cover", "series_cover", "series_cover_url") == "" {
		if cover := mapString(out, "cover_url"); cover != "" {
			out["cover"] = cover
		}
	}
	return out
}

func hongguoBookmallVideoID(row map[string]any) string {
	if id := mapString(row, "first_vid"); hongguoNumericID.MatchString(id) {
		return id
	}
	if episode, ok := row["episode"].(map[string]any); ok {
		if id := mapString(episode, "videoId", "video_id", "vid"); hongguoNumericID.MatchString(id) {
			return id
		}
	}
	if detail, ok := row["video_detail"].(map[string]any); ok {
		if id := mapString(detail, "first_vid", "vid", "video_id", "videoId"); hongguoNumericID.MatchString(id) {
			return id
		}
	}
	if id := mapString(row, "vid", "video_id", "videoId"); hongguoNumericID.MatchString(id) {
		return id
	}
	return hongguoRecommendationVideoID(row, 0)
}
