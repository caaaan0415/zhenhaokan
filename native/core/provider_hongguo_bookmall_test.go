package core

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHongguoLikePayloadUsesEpisodeAndSeries(t *testing.T) {
	encoded, err := json.Marshal(hongguoLikePayload("10001", "20002", true))
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(encoded, &body); err != nil {
		t.Fatal(err)
	}
	if body["object_id"] != "20002" || body["video_id"] != "10001" || body["action_type"] != float64(3) || body["object_type"] != float64(6) || body["action_category"] != float64(1) || body["action_reason_remark"] != "like_click" {
		t.Fatalf("like body %#v", body)
	}
	shark, _ := body["shark_param"].(map[string]any)
	business, _ := body["business_param"].(map[string]any)
	if shark["enter_from"] != "MainFragmentActivity" || shark["page_list"] != "MainFragmentActivity" || shark["previous_page"] != "" {
		t.Fatalf("shark %#v", shark)
	}
	if business["book_id"] != float64(0) || business["has_aigc_content"] != false || business["modify_count"] != float64(0) {
		t.Fatalf("business %#v", business)
	}
	cancel, err := json.Marshal(hongguoLikePayload("10001", "20002", false))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cancel), `"action_type":4`) {
		t.Fatalf("cancel body %s", cancel)
	}
}

func TestHongguoLikeDuplicateCountsAsDone(t *testing.T) {
	if !hongguoLikeDuplicate(map[string]any{"code": json.Number("1001"), "message": "重复操作"}) {
		t.Fatal("duplicate add")
	}
	if hongguoLikeDuplicate(map[string]any{"code": json.Number("0"), "message": "请求成功"}) {
		t.Fatal("success is not a duplicate")
	}
}

func TestHongguoLowestVideoIDSkipsIncompleteLists(t *testing.T) {
	detail := map[string]any{"video_list": []any{
		map[string]any{"vid": "800003", "vid_index": "3"},
		map[string]any{"vid": "bad", "vid_index": "1"},
		map[string]any{"vid": "800002", "vid_index": "2"},
	}}
	if id := hongguoLowestVideoID(detail); id != "800002" {
		t.Fatalf("lowest video %s", id)
	}
}

func TestHongguoBookmallParsesTabAndEpisode(t *testing.T) {
	tab := map[string]any{"data": map[string]any{"tab_item": []any{
		map[string]any{"tab_type": json.Number("3"), "cell_id": "111", "plan_id": "9"},
		map[string]any{"tab_type": json.Number("16"), "cell_id": "7294257141911650341", "plan_id": "42"},
	}}}
	cellID, planID, tabType := hongguoBookmallCell(tab)
	if cellID != "7294257141911650341" || planID != "42" || tabType != "16" {
		t.Fatalf("cell %s plan %s tab %s", cellID, planID, tabType)
	}
	feed := map[string]any{"data": map[string]any{
		"has_more":   true,
		"session_id": "sess",
		"cell_data": []any{map[string]any{"videos": []any{
			map[string]any{
				"series":  map[string]any{"id": "700001", "title": "测试剧", "cover": "https://example.test/a.jpg"},
				"episode": map[string]any{"videoId": "800001"},
			},
		}}},
	}}
	page, err := hongguoBookmallPage(feed, hongguoRecommendationQuery{Genre: "recommend"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Dramas) != 1 || page.Dramas[0].SourceID != "700001" || page.Dramas[0].Title != "测试剧" || page.Dramas[0].SourceVideoID != "800001" {
		t.Fatalf("%+v", page.Dramas)
	}
	if !page.HasMore || page.NextOffset != 1 || page.SessionID != "sess" {
		t.Fatalf("%+v", page)
	}
	live := map[string]any{"data": map[string]any{
		"has_more":    json.Number("1"),
		"next_offset": json.Number("6"),
		"session_id":  "live-session",
		"cell_view": map[string]any{"cell_data": []any{
			map[string]any{"video_data": []any{map[string]any{
				"series_id": "7702042619253115929",
				"video_detail": map[string]any{
					"series_id": "7702042619253115929", "series_title": "书城剧",
					"series_cover": "https://example.test/cover.jpg", "first_vid": "880001", "episode": true,
				},
			}}},
			map[string]any{"video_detail": map[string]any{"series_title": "没有编号"}},
		}},
	}}
	livePage, err := hongguoBookmallPage(live, hongguoRecommendationQuery{Genre: "recommend"})
	if err != nil {
		t.Fatal(err)
	}
	if len(livePage.Dramas) != 1 || livePage.Dramas[0].SourceID != "7702042619253115929" || livePage.Dramas[0].Title != "书城剧" || livePage.Dramas[0].SourceVideoID != "880001" || !livePage.HasMore || livePage.NextOffset != 6 {
		t.Fatalf("%+v", livePage)
	}
	query := hongguoBookmallCellQuery(cellID, planID, tabType, hongguoRecommendationQuery{Offset: 12, SessionID: "sess"})
	if query.Get("cell_id") != cellID || query.Get("client_req_type") != "2" || query.Get("limit") != "0" || query.Get("offset") != "12" || query.Get("tab_type") != "16" {
		t.Fatalf("cell query %s", query.Encode())
	}
	tabQuery := hongguoBookmallTabQuery(hongguoRecommendationQuery{})
	if tabQuery.Get("client_req_type") != "4" || tabQuery.Get("tab_type") != "16" || tabQuery.Get("bottom_tab_type") != "7" || !strings.Contains(tabQuery.Get("stream_count"), `"StreamCount":1`) {
		t.Fatalf("tab query %s", tabQuery.Encode())
	}
}

func TestLiveHongguoBookmallPlayback(t *testing.T) {
	if os.Getenv("CHECK_LIVE_HONGGUO") != "true" && os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_HONGGUO=true to request the Hongguo bookmall and one playback address")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	page, err := engine.downloader.fetchHongguoRecommendations(ctx, hongguoRecommendationQuery{Genre: "recommend"})
	if err != nil || len(page.Dramas) == 0 {
		t.Fatalf("bookmall failed: count=%d err=%v", len(page.Dramas), err)
	}
	drama := page.Dramas[0]
	videoID := drama.SourceVideoID
	if !hongguoNumericID.MatchString(videoID) {
		videoID, err = engine.downloader.hongguoFirstEpisodeVideoID(ctx, drama.SourceID)
		if err != nil {
			t.Fatal(err)
		}
	}
	media, err := engine.downloader.resolveHongguoAppMedia(ctx, videoID)
	if err != nil {
		t.Fatal(err)
	}
	if media.URL == "" && len(media.Variants) == 0 {
		t.Fatal("playback address empty")
	}
	t.Logf("bookmall=%d title=%s series=%s video=%s quality=%d url=%t variants=%d", len(page.Dramas), drama.Title, drama.SourceID, videoID, media.Quality, media.URL != "", len(media.Variants))
}
