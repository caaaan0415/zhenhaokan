package core

import (
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"testing"
	"time"
)

func TestHongguoOrderedContentTypes(t *testing.T) {
	if got := hongguoOrderedContentTypes("1001"); !reflect.DeepEqual(got, []string{"1001", "1004"}) {
		t.Errorf("1001 应先用 PUGC 键: %v", got)
	}
	for _, known := range []string{"1004", "", "1003", "1"} {
		if got := hongguoOrderedContentTypes(known); !reflect.DeepEqual(got, []string{"1004", "1001"}) {
			t.Errorf("已知 %q 应 1004 在前: %v", known, got)
		}
	}
}

func TestHongguoPlaybackRouteOrder(t *testing.T) {
	now := time.Now()
	client := &hongguoAppClient{playbackHealth: map[string]hongguoPlaybackHealth{
		"v5-a": {emptyUntil: now.Add(30 * time.Second)},
		"v5-b": {errorUntil: now.Add(5 * time.Second)},
	}}
	keys := []string{"v5-a", "v5-b", "preload-reading", "preload-b"}
	want := []string{"preload-reading", "preload-b", "v5-b", "v5-a"}
	if got := client.orderHongguoPlaybackRoutes(keys, now); !reflect.DeepEqual(got, want) {
		t.Errorf("健康端点在前、冷却中的按恢复先后排后: got %v want %v", got, want)
	}

	expired := &hongguoAppClient{playbackHealth: map[string]hongguoPlaybackHealth{
		"v5-a": {errorUntil: now.Add(-time.Second)},
	}}
	if got := expired.orderHongguoPlaybackRoutes(keys, now); !reflect.DeepEqual(got, keys) {
		t.Errorf("冷却过期应恢复默认顺序: got %v", got)
	}

	allCooled := &hongguoAppClient{playbackHealth: map[string]hongguoPlaybackHealth{
		"v5-a":            {emptyUntil: now.Add(9 * time.Second)},
		"v5-b":            {emptyUntil: now.Add(30 * time.Second)},
		"preload-reading": {errorUntil: now.Add(2 * time.Second)},
		"preload-b":       {errorUntil: now.Add(6 * time.Second)},
	}}
	if got := allCooled.orderHongguoPlaybackRoutes(keys, now); !reflect.DeepEqual(got, []string{"preload-reading", "preload-b", "v5-a", "v5-b"}) {
		t.Errorf("全部冷却也应全部保留并按恢复先后排: got %v", got)
	}
}

func TestHongguoPlaybackRouteCooldownRecording(t *testing.T) {
	now := time.Now()
	client := &hongguoAppClient{}
	client.noteHongguoPlaybackRoute("v5-a", true, now)
	client.noteHongguoPlaybackRoute("v5-b", false, now)
	if until := client.playbackHealth["v5-a"].emptyUntil; !until.Equal(now.Add(hongguoPlaybackEmptyCooldown)) {
		t.Errorf("空包应冷却 30 秒: %v", until)
	}
	if until := client.playbackHealth["v5-b"].errorUntil; !until.Equal(now.Add(hongguoPlaybackErrorCooldown)) {
		t.Errorf("报错应冷却 5 秒: %v", until)
	}
	client.clearHongguoPlaybackRoute("v5-a")
	if _, found := client.playbackHealth["v5-a"]; found {
		t.Errorf("成功应清除冷却")
	}
}

func TestHongguoPlaybackSettings(t *testing.T) {
	var missing *hongguoPlaybackSettings
	if missing.versionCode() != hongguoMobileV5VersionCode || missing.versionName() != hongguoMobileV5VersionName || missing.deviceLevel() != 1 {
		t.Errorf("nil 设置应回退内置默认值")
	}
	empty := &hongguoPlaybackSettings{VersionCode: "abc", VersionName: " ", DeviceLevel: 9}
	if empty.versionCode() != hongguoMobileV5VersionCode || empty.versionName() != hongguoMobileV5VersionName || empty.deviceLevel() != 1 {
		t.Errorf("无效值应逐项回退默认值")
	}
	configured := &hongguoPlaybackSettings{VersionCode: "74999", VersionName: "7.4.9.9", DeviceLevel: 0}
	if configured.versionCode() != "74999" || configured.versionName() != "7.4.9.9" || configured.deviceLevel() != 0 {
		t.Errorf("有效值应生效")
	}
}

func TestSelectHongguoAppMediaCodecs(t *testing.T) {
	h264 := map[string]any{
		"video_list": []any{
			map[string]any{
				"video_meta": map[string]any{"codec_type": "bytevc2", "vheight": 1080},
				"main_url":   "https://cdn.example.com/bytevc2.mp4",
			},
			map[string]any{
				"video_meta": map[string]any{"codec_type": "h264", "vheight": 720},
				"main_url":   "https://cdn.example.com/h264.mp4",
			},
		},
	}
	media, err := selectHongguoAppMedia(h264)
	if err != nil {
		t.Fatalf("应选出 h264 流: %v", err)
	}
	if media.URL != "https://cdn.example.com/h264.mp4" || media.Quality != 720 {
		t.Errorf("应选 720P h264: %+v", media)
	}

	bytevc2Only := map[string]any{
		"video_list": []any{
			map[string]any{
				"video_meta": map[string]any{"codec_type": "bytevc2", "vheight": 1080},
				"main_url":   "https://cdn.example.com/bytevc2.mp4",
			},
		},
	}
	if _, err := selectHongguoAppMedia(bytevc2Only); !errors.Is(err, errHongguoUndecodable) {
		t.Errorf("只有 bytevc2 应报不可解码: %v", err)
	}

	brokenKey := map[string]any{
		"video_list": []any{
			map[string]any{
				"video_meta":   map[string]any{"codec_type": "h264", "vheight": 720},
				"main_url":     "https://cdn.example.com/h264.mp4",
				"encrypt_info": map[string]any{"spade_a": "garbage"},
			},
		},
	}
	if _, err := selectHongguoAppMedia(brokenKey); err == nil || errors.Is(err, errHongguoUndecodable) {
		t.Errorf("密钥损坏应报密钥错误而不是不可解码: %v", err)
	}
}

func TestParseHongguoSearchTabContentTypes(t *testing.T) {
	tab := map[string]any{
		"tab_type": "11",
		"has_more": true,
		"data": []any{
			map[string]any{
				"video_data": []any{
					map[string]any{
						"content_type": 1003,
						"series_id":    "7674941488828009497",
						"title":        "《我的妹妹不可爱》",
						"cover":        "https://cdn.example.com/cover.heic",
						"album_info": map[string]any{
							"album_id_str":   "7674941488828009497",
							"title":          "《我的妹妹不可爱》",
							"episode_cnt":    15,
							"series_status":  0,
							"sub_title_list": []any{"更新至15集"},
						},
					},
					map[string]any{
						"content_type": 1004,
						"series_id":    "7710949750647819288",
						"series_title": "我的妹妹不省心",
						"episode_cnt":  130,
					},
				},
			},
		},
	}
	entry, contentTypes, err := parseHongguoSearchTab(tab)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(entry.Dramas) != 2 {
		t.Fatalf("应解析出 2 部剧: %d", len(entry.Dramas))
	}
	if contentTypes["7674941488828009497"] != "1003" || contentTypes["7710949750647819288"] != "1004" {
		t.Errorf("内容类型记录错误: %v", contentTypes)
	}
	for _, drama := range entry.Dramas {
		if drama.SourceID == "7674941488828009497" && drama.Remark != "更新至15集" {
			t.Errorf("合集应带更新状态文案: %q", drama.Remark)
		}
	}
}

func TestHongguoFallbackAPIAllowed(t *testing.T) {
	cases := map[string]bool{
		"https://v95-reading-video.qznovelvod.com/fplay": true,
		"https://api.snssdk.com/fplay":                   true,
		"https://vod.fqnovel.com/fplay":                  true,
		"http://cdn.qznovelvod.com/fplay":                false,
		"https://example.com/fplay":                      false,
	}
	for raw, want := range cases {
		parsed, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("解析 %s: %v", raw, err)
		}
		if got := hongguoFallbackAPIAllowed(parsed); got != want {
			t.Errorf("%s → %v，期望 %v", raw, got, want)
		}
	}
	if hongguoFallbackAPIAllowed(nil) {
		t.Errorf("nil 地址应拒绝")
	}
}

func TestHongguoModelObject(t *testing.T) {
	if model, ok := hongguoModelObject(json.RawMessage(`{"fallback_api":"https://x"}`)); !ok || model["fallback_api"] != "https://x" {
		t.Errorf("对象模型应直接解析: %+v", model)
	}
	if _, ok := hongguoModelObject(json.RawMessage(`"{\"a\":1}"`)); !ok {
		t.Errorf("字符串内嵌 JSON 应解析")
	}
	if _, ok := hongguoModelObject(json.RawMessage(`"eyJhIjoxfQ=="`)); !ok {
		t.Errorf("base64 字符串模型应解析")
	}
	if _, ok := hongguoModelObject(json.RawMessage(``)); ok {
		t.Errorf("空数据应拒绝")
	}
	if _, ok := hongguoModelObject(json.RawMessage(`null`)); ok {
		t.Errorf("null 应拒绝")
	}
}
