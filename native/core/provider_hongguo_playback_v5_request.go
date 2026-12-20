package core

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	hongguoMobileV5BaseURL     = "https://api5-normal-sinfonlinea.fqnovel.com"
	hongguoMobileV5FallbackURL = "https://api5-normal-sinfonlineb.fqnovel.com"
	hongguoMobileV5PlayerPath  = "/novel/player/multi_video_model/player/v1"
	hongguoMobileV5VersionCode = "74532"
	hongguoMobileV5VersionName = "7.4.5.32"
	hongguoMobileV5Channel     = "vivo_8662_64"
	hongguoMobileV5DeviceType  = "PGT-AN10"
	hongguoMobileV5OSVersion   = "12"
)

func hongguoMobileV5Payload(videoID, contentType string) map[string]any {
	return map[string]any{
		"biz_param": map[string]any{
			"detail_page_version":       0,
			"device_level":              1,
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

func hongguoMobileV5Pairs(deviceID, installID string) []hongguoPlaybackV5Pair {
	return []hongguoPlaybackV5Pair{
		{Key: "aid", Value: "8662"},
		{Key: "app_name", Value: "novelread"},
		{Key: "version_code", Value: hongguoMobileV5VersionCode},
		{Key: "version_name", Value: hongguoMobileV5VersionName},
		{Key: "manifest_version_code", Value: hongguoMobileV5VersionCode},
		{Key: "channel", Value: hongguoMobileV5Channel},
		{Key: "device_platform", Value: "android"},
		{Key: "device_type", Value: hongguoMobileV5DeviceType},
		{Key: "os_version", Value: hongguoMobileV5OSVersion},
		{Key: "update_version_code", Value: hongguoMobileV5VersionCode},
		{Key: "iid", Value: installID},
		{Key: "cdid", Value: uuidLike()},
		{Key: "device_id", Value: deviceID},
	}
}

func (downloader *Downloader) resolveHongguoMobileV5Media(ctx context.Context, videoID, contentType string) (providerMedia, error) {
	deviceID, installID, err := downloader.ensureHongguoMobileV5Device(ctx)
	if err != nil {
		return providerMedia{}, err
	}
	body, err := json.Marshal(hongguoMobileV5Payload(videoID, contentType))
	if err != nil {
		return providerMedia{}, err
	}
	now := time.Now()
	requestURL, headers, err := hongguoPlaybackV5SignerDefault().signJS(
		hongguoMobileV5BaseURL+hongguoMobileV5PlayerPath,
		hongguoMobileV5Pairs(deviceID, installID),
		body,
		now,
	)
	if err != nil {
		return providerMedia{}, err
	}
	result, err := downloader.hongguoMobileV5Request(ctx, requestURL, headers, body)
	if err == nil {
		if media, mediaErr := hongguoAppMediaFromResult(result, videoID); mediaErr == nil {
			return media, nil
		} else {
			err = mediaErr
		}
	}
	// The same signer is valid against the second public playback host. Try it only
	// after the first endpoint returned an empty/invalid response.
	fallbackURL, fallbackHeaders, signErr := hongguoPlaybackV5SignerDefault().signJS(
		hongguoMobileV5FallbackURL+hongguoMobileV5PlayerPath,
		hongguoMobileV5Pairs(deviceID, installID),
		body,
		time.Now(),
	)
	if signErr == nil {
		if fallbackResult, fallbackErr := downloader.hongguoMobileV5Request(ctx, fallbackURL, fallbackHeaders, body); fallbackErr == nil {
			if media, mediaErr := hongguoAppMediaFromResult(fallbackResult, videoID); mediaErr == nil {
				return media, nil
			}
		}
	}
	preloadBody, compressErr := json.Marshal(hongguoMobileV5PreloadPayload(videoID, contentType))
	if compressErr == nil {
		preloadBody, compressErr = hongguoMobileV5Gzip(preloadBody)
	}
	if compressErr == nil {
		for _, host := range []string{"https://reading.snssdk.com", hongguoMobileV5FallbackURL} {
			preloadURL, preloadHeaders, signErr := hongguoPlaybackV5SignerDefault().signJS(
				host+"/novel/player/multi_video_model/preload/v1",
				hongguoMobileV5CurrentAppPairs(deviceID, installID),
				preloadBody,
				time.Now(),
			)
			if signErr != nil {
				continue
			}
			preloadHeaders.Set("Content-Encoding", "gzip")
			preloadHeaders.Set("Accept", "application/json")
			preloadHeaders.Set("User-Agent", "okhttp/4.12.0")
			if result, requestErr := downloader.hongguoMobileV5Request(ctx, preloadURL, preloadHeaders, preloadBody); requestErr == nil {
				if media, mediaErr := hongguoAppMediaFromResult(result, videoID); mediaErr == nil {
					return media, nil
				}
			}
		}
	}
	return providerMedia{}, fmt.Errorf("红果 mobileV5 播放失败: %w", err)
}

func (downloader *Downloader) hongguoMobileV5Request(ctx context.Context, requestURL string, headers http.Header, body []byte) (map[string]any, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, values := range headers {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	response, err := downloader.doPreparedCatalogRequest(request, 20*time.Second, nil)
	if err != nil {
		return nil, err
	}
	content, readErr := io.ReadAll(io.LimitReader(response.Body, providerMaxBodyBytes+1))
	response.Body.Close()
	if readErr != nil {
		return nil, readErr
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("红果 mobileV5 播放接口 HTTP %d", response.StatusCode)
	}
	if len(content) == 0 {
		return nil, errors.New("红果 mobileV5 播放接口返回空包")
	}
	if len(content) > providerMaxBodyBytes {
		return nil, errors.New("红果 mobileV5 播放接口返回数据过大")
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil || result == nil {
		return nil, errors.New("红果 mobileV5 播放接口返回格式异常")
	}
	code := firstNonEmpty(mapString(result, "code", "Code", "status_code"), mapString(nestedMap(result, "BaseResp"), "StatusCode"))
	if code != "" && code != "0" {
		return nil, fmt.Errorf("红果 mobileV5 播放接口暂不可用（%s）", truncate(strings.TrimSpace(code), 20))
	}
	return result, nil
}

func hongguoMobileV5CurrentAppPairs(deviceID, installID string) []hongguoPlaybackV5Pair {
	return []hongguoPlaybackV5Pair{
		{Key: "aid", Value: "8662"},
		{Key: "app_name", Value: "novelread"},
		{Key: "version_code", Value: hongguoMobileV5VersionCode},
		{Key: "version_name", Value: hongguoMobileV5VersionName},
		{Key: "manifest_version_code", Value: hongguoMobileV5VersionCode},
		{Key: "update_version_code", Value: hongguoMobileV5VersionCode},
		{Key: "os", Value: "android"},
		{Key: "ssmix", Value: "a"},
		{Key: "channel", Value: "update_64"},
		{Key: "device_platform", Value: "android"},
		{Key: "device_type", Value: "25053RT47C"},
		{Key: "device_brand", Value: "Redmi"},
		{Key: "os_version", Value: "16"},
		{Key: "os_api", Value: "36"},
		{Key: "ac", Value: "wifi"},
		{Key: "language", Value: "zh"},
		{Key: "host_abi", Value: "arm64-v8a"},
		{Key: "iid", Value: installID},
		{Key: "cdid", Value: uuidLike()},
		{Key: "device_id", Value: deviceID},
	}
}

func hongguoMobileV5PreloadPayload(videoID, contentType string) map[string]any {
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
		"dr_scene":           "preload",
		"mixed_video_id_map": map[string]any{contentType: []string{videoID}},
	}
}

func hongguoMobileV5Gzip(body []byte) ([]byte, error) {
	var out bytes.Buffer
	writer := gzip.NewWriter(&out)
	if _, err := writer.Write(body); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
