package core

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func decodeHongguoPlanFixture(t *testing.T, raw string) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var payload map[string]any
	if err := decoder.Decode(&payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestHongguoPlanPathStaysOutOfPlaybackDeviceRotation(t *testing.T) {
	if hongguoRequestUsesRegisteredDevice(hongguoPlanPath) {
		t.Fatal("plan path joined playback device rotation")
	}
	if isHongguoPlaybackPath(hongguoPlanPath) {
		t.Fatal("plan path is a playback path")
	}
}

func TestHongguoPlanSeasonQuery(t *testing.T) {
	query := hongguoPlanSeasonQuery("7621200213801176126", "single_col_same_ip_series")
	for key, want := range map[string]string{
		"scene": "10", "from": "single_col_same_ip_series", "offset": "0", "limit": "0",
		"total_chapter_num": "0", "current_chapter_num": "0", "post_id": "0",
		"is_horizontal_screen": "false", "bookstore_tab": "0", "bookstore_tab_type": "0",
		"book_id": "7621200213801176126", "filter_ids": "7621200213801176126",
	} {
		if query.Get(key) != want {
			t.Fatalf("%s = %q", key, query.Get(key))
		}
	}
}

func TestParseHongguoPlanSeasonRows(t *testing.T) {
	payload := decodeHongguoPlanFixture(t, `{
		"code": 0,
		"data": [{"video_data": [
			{"series_id": 7621200213801176126, "vid": "7621201111111111111", "episode_cnt": 80, "title": "示例第一季", "secondary_info_list": [{"content": "第1季"}]},
			{"series_id": "7628202881140657177", "vid": "7628204794481495065", "episode_cnt": 90, "title": "示例第二季", "season_index": 2, "secondary_info_list": [{"content": "第2季"}]},
			{"series_id": "7691518344146455576", "title": "示例第三季", "vid": "7691520694017854526", "episode_cnt": 1, "subscribe_item": {"item_id": "9"}, "secondary_info_list": [{"content": "第3季"}]},
			{"series_id": "123", "title": "禁播季", "vid": "789", "episode_cnt": 10, "disable_play": true},
			{"series_id": "456", "title": "未就绪", "episode_cnt": 0},
			{"series_id": "7621200213801176126", "title": "重复"}
		]}]
	}`)
	rows, err := parseHongguoPlanSeasonRows(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].id != "7621200213801176126" || !rows[0].playable || rows[0].number != 1 || rows[0].unit != "季" {
		t.Fatalf("first = %+v", rows)
	}
	if rows[1].id != "7628202881140657177" || !rows[1].playable || rows[1].number != 2 {
		t.Fatalf("second = %+v", rows[1])
	}
	if rows[2].playable || rows[2].number != 3 {
		t.Fatalf("upcoming = %+v", rows[2])
	}
	picks, err := hongguoMergePlanSeasons(rows[0].id, "示例第一季", rows, nil)
	if err != nil || len(picks) != 3 || !picks[0].playable || picks[1].drama.SourceID != rows[1].id || picks[2].playable {
		t.Fatalf("picks = %+v err=%v", picks, err)
	}
}

func TestParseHongguoPlanSeasonRowsRejectsBadPayload(t *testing.T) {
	for _, raw := range []string{`{}`, `{"code":1,"data":[]}`, `{"code":0,"data":{}}`, `{"code":0,"data":[{"video_data":{}}]}`} {
		if _, err := parseHongguoPlanSeasonRows(decodeHongguoPlanFixture(t, raw)); !errors.Is(err, errHongguoPlanSeasons) {
			t.Fatalf("%s err = %v", raw, err)
		}
	}
	empty, err := parseHongguoPlanSeasonRows(decodeHongguoPlanFixture(t, `{"code":0,"data":[]}`))
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty = %+v err=%v", empty, err)
	}
}

func TestParseHongguoPlanSeasonIndexAndConflict(t *testing.T) {
	rows, err := parseHongguoPlanSeasonRows(decodeHongguoPlanFixture(t, `{
		"code": 0,
		"data": [{"video_data": [
			{"series_id": "11", "title": "只有季号", "season_index": 2, "vid": "22", "episode_cnt": 8}
		]}]
	}`))
	if err != nil || len(rows) != 1 || rows[0].number != 2 || rows[0].unit != "季" || !rows[0].playable {
		t.Fatalf("index row = %+v err=%v", rows, err)
	}
	if _, err := parseHongguoPlanSeasonRows(decodeHongguoPlanFixture(t, `{
		"code": 0,
		"data": [{"video_data": [
			{"series_id": "11", "title": "冲突", "season_index": 3, "secondary_info_list": [{"content": "第2季"}], "vid": "22", "episode_cnt": 8}
		]}]
	}`)); !errors.Is(err, errHongguoPlanSeasonConflict) {
		t.Fatal(err)
	}
	skipped, err := parseHongguoPlanSeasonRows(decodeHongguoPlanFixture(t, `{
		"code": 0,
		"data": [{"video_data": [
			{"series_id": "11", "title": "示例第二季", "vid": "22", "episode_cnt": 8}
		]}]
	}`))
	if err != nil || len(skipped) != 0 {
		t.Fatalf("title-only = %+v err=%v", skipped, err)
	}
}

func TestHongguoMergePlanSeasonsReciprocal(t *testing.T) {
	primary := []hongguoPlanRow{{
		id: "7628202881140657177", title: "示例第二季", number: 2, unit: "季", episodes: 90, playable: true,
	}}
	if picks, err := hongguoMergePlanSeasons("7621200213801176126", "示例第一季", primary, nil); err != nil || picks != nil {
		t.Fatalf("missing current = %+v err=%v", picks, err)
	}
	reciprocal := []hongguoPlanRow{{
		id: "7621200213801176126", title: "示例第一季", number: 1, unit: "季", episodes: 80, playable: true,
	}}
	picks, err := hongguoMergePlanSeasons("7621200213801176126", "", primary, reciprocal)
	if err != nil || len(picks) != 2 || picks[0].number != 1 || picks[0].drama.SourceID != "7621200213801176126" || !picks[0].playable || picks[1].number != 2 {
		t.Fatalf("merged = %+v err=%v", picks, err)
	}
	conflict := []hongguoPlanRow{{
		id: "7621200213801176126", title: "示例第一季", number: 2, unit: "季", episodes: 80, playable: true,
	}}
	if _, err := hongguoMergePlanSeasons("7621200213801176126", "", primary, conflict); !errors.Is(err, errHongguoPlanSeasonConflict) {
		t.Fatal(err)
	}
}
