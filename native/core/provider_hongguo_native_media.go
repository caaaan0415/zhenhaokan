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

// errHongguoUndecodable 标记端点有回模型、但流全是系统解不了的编码（bytevc2）；
// 上层据此发起 OS 播放器兼容请求与 fallback_api 协商。
var errHongguoUndecodable = errors.New("红果 App 未返回兼容的媒体，已跳过不支持的编码")

// hongguoOrderedContentTypes 决定 mixed_video_id_map 键的尝试顺序：详情/搜索
// 记过内容类型就先用对的键，没记录时保持 1004 在前。
func hongguoOrderedContentTypes(known string) []string {
	if known == "1001" {
		return []string{"1001", "1004"}
	}
	return []string{"1004", "1001"}
}

var hongguoLegacyPlaybackRoutes = []struct{ key, path string }{
	{"legacy-multi", hongguoPlaybackMultiPath},
	{"legacy-player", hongguoPlaybackPath},
	{"legacy-default", hongguoPlaybackDefaultPath},
}

func (downloader *Downloader) resolveHongguoAppMedia(ctx context.Context, videoID string) (providerMedia, error) {
	if !hongguoNumericID.MatchString(videoID) {
		return providerMedia{}, errors.New("红果视频 ID 无效")
	}
	var lastErr error
	for _, contentType := range hongguoOrderedContentTypes(downloader.hongguoContentType(videoID)) {
		if media, err := downloader.resolveHongguoMobileV5Media(ctx, videoID, contentType); err == nil {
			return media, nil
		} else {
			lastErr = err
		}
		client := downloader.hongguoClient()
		client.mu.Lock()
		routes := client.orderHongguoPlaybackRoutes(hongguoLegacyRouteKeys(), time.Now())
		client.mu.Unlock()
		for _, route := range routes {
			result, err := downloader.hongguoAppRequest(ctx, http.MethodPost, hongguoLegacyPlaybackPath(route), nil, hongguoPlaybackPayload(videoID, contentType))
			client.mu.Lock()
			if err == nil {
				client.clearHongguoPlaybackRoute(route)
			} else {
				client.noteHongguoPlaybackRoute(route, strings.Contains(err.Error(), "空包") || strings.Contains(err.Error(), "格式异常"), time.Now())
			}
			client.mu.Unlock()
			if err != nil {
				lastErr = err
				continue
			}
			media, err := hongguoAppMediaFromResult(result, videoID)
			if err == nil {
				return media, nil
			}
			lastErr = err
		}
	}
	return providerMedia{}, lastErr
}

func hongguoLegacyRouteKeys() []string {
	keys := make([]string, 0, len(hongguoLegacyPlaybackRoutes))
	for _, route := range hongguoLegacyPlaybackRoutes {
		keys = append(keys, route.key)
	}
	return keys
}

func hongguoLegacyPlaybackPath(key string) string {
	for _, route := range hongguoLegacyPlaybackRoutes {
		if route.key == key {
			return route.path
		}
	}
	return ""
}

func hongguoPlaybackPayload(videoID, contentType string) map[string]any {
	return map[string]any{
		"biz_param": map[string]any{
			"detail_page_version":       0,
			"device_level":              4,
			"disable_digg_stat":         false,
			"disable_video_relate_book": false,
			"need_all_video_definition": true,
			"need_mp4_align":            false,
			"use_os_player":             false,
			"use_server_dns":            false,
			"video_platform":            1024,
		},
		"dr_scene":           "player",
		"mixed_video_id_map": map[string]any{contentType: []string{videoID}},
	}
}

func hongguoAppMediaFromResult(result map[string]any, videoID string) (providerMedia, error) {
	media, err, _ := hongguoAppMediaFromResultEx(result, videoID)
	return media, err
}

// hongguoAppMediaFromResultEx 额外带回模型里的 fallback_api 地址，供编码协商使用。
func hongguoAppMediaFromResultEx(result map[string]any, videoID string) (providerMedia, error, string) {
	data := nestedMap(result, "data")
	if item, ok := data[videoID].(map[string]any); ok {
		if encoded, ok := item["video_model"].(string); ok && encoded != "" {
			data = map[string]any{"video_model": encoded}
		}
	}
	model, _ := data["video_model"].(map[string]any)
	fallbackURL := mapString(model, "fallback_api")
	if encoded, ok := data["video_model"].(string); ok && encoded != "" {
		if decoded, err := decodeHongguoBase64(encoded); err == nil && len(decoded) > 0 {
			encoded = string(decoded)
		}
		decoder := json.NewDecoder(strings.NewReader(encoded))
		decoder.UseNumber()
		if err := decoder.Decode(&model); err != nil {
			return providerMedia{}, errors.New("红果 App 播放信息格式异常"), ""
		}
		fallbackURL = mapString(model, "fallback_api")
	}
	if len(model) == 0 {
		if rows := anyList(data["video_list"]); len(rows) > 0 {
			model = map[string]any{
				"video_list":     data["video_list"],
				"video_duration": data["video_duration"],
				"duration":       data["duration"],
			}
		}
	}
	media, err := selectHongguoAppMedia(model)
	return media, err, fallbackURL
}

func selectHongguoAppMedia(model map[string]any) (providerMedia, error) {
	variants := anyList(model["video_list"])
	if rows, ok := model["video_list"].(map[string]any); ok && len(variants) == 0 {
		keys := make([]string, 0, len(rows))
		for key := range rows {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			variants = append(variants, rows[key])
		}
	}
	duration, _ := strconv.ParseFloat(mapString(model, "video_duration", "duration"), 64)
	var keyErr error
	type scoredMedia struct {
		media providerMedia
		score int
	}
	var choices []scoredMedia
	for _, row := range variants {
		variant, _ := row.(map[string]any)
		meta := nestedMap(variant, "video_meta")
		codec := strings.ToLower(mapString(meta, "codec_type"))
		if codec == "bytevc2" || strings.Contains(strings.ToLower(mapString(variant, "gear_des_key")), "bytevc2") {
			continue
		}
		addresses := hongguoMediaAddresses(variant)
		if len(addresses) == 0 {
			continue
		}
		media := providerMedia{Referer: "https://novel.snssdk.com/", Duration: time.Duration(duration * float64(time.Second))}
		encryption := nestedMap(variant, "encrypt_info")
		spade := mapString(encryption, "spade_a")
		if spade != "" || encryption["encrypt"] == true || mapString(encryption, "encryption_method") == "cenc-aes-ctr" {
			var err error
			media.CENCKey, err = hongguoContentKey(spade)
			if err != nil {
				keyErr = err
				continue
			}
		}
		height, _ := strconv.Atoi(mapString(meta, "vheight"))
		if definition, err := strconv.Atoi(hongguoQualityNumber.FindString(mapString(meta, "definition"))); err == nil && definition > 0 {
			height = definition
		} else if width, _ := strconv.Atoi(mapString(meta, "vwidth")); width > 0 && (height == 0 || width < height) {
			height = width
		}
		media.Quality = height
		quality := height * 10
		if codec == "h264" || codec == "avc1" {
			quality++
		}
		for _, address := range addresses {
			media.URL = address
			choices = append(choices, scoredMedia{media: media, score: quality})
		}
	}
	if len(choices) > 0 {
		sort.SliceStable(choices, func(i, j int) bool { return choices[i].score > choices[j].score })
		selected := choices[0].media
		for _, choice := range choices {
			selected.Variants = append(selected.Variants, choice.media)
		}
		return selected, nil
	}
	if keyErr != nil {
		return providerMedia{}, fmt.Errorf("红果 App 媒体密钥不可用: %w", keyErr)
	}
	return providerMedia{}, errHongguoUndecodable
}

func hongguoMediaAddresses(info map[string]any) []string {
	var addresses []string
	seen := map[string]bool{}
	var add func(any)
	add = func(value any) {
		switch value := value.(type) {
		case string:
			address := strings.TrimSpace(value)
			if len(address) > 8192 {
				return
			}
			if !isProviderHTTPMediaURL(address) {
				decoded, err := decodeHongguoBase64(address)
				if err != nil {
					return
				}
				address = strings.TrimSpace(string(decoded))
			}
			if isProviderHTTPMediaURL(address) && !seen[address] {
				seen[address] = true
				addresses = append(addresses, address)
			}
		case []any:
			for _, item := range value {
				add(item)
			}
		}
	}
	for _, key := range []string{"main_url", "backup_url", "backup_url_1", "backup_url_2", "backup_urls", "url_list"} {
		add(info[key])
	}
	return addresses
}
