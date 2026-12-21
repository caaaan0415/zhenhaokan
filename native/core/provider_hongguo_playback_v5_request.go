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
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	hongguoMobileV5BaseURL     = "https://api5-normal-sinfonlinea.fqnovel.com"
	hongguoMobileV5FallbackURL = "https://api5-normal-sinfonlineb.fqnovel.com"
	hongguoMobileV5PlayerPath  = "/novel/player/multi_video_model/player/v1"
	hongguoMobileV5PreloadPath = "/novel/player/multi_video_model/preload/v1"
	hongguoMobileV5VersionCode = "74532"
	hongguoMobileV5VersionName = "7.4.5.32"
	hongguoMobileV5Channel     = "vivo_8662_64"
	hongguoMobileV5DeviceType  = "PGT-AN10"
	hongguoMobileV5OSVersion   = "12"
)

// errHongguoEmptyPlayback 是端点返回 200 空正文的标记；健康度按它给 30 秒冷却，
// 其他请求错误给 5 秒冷却。
var errHongguoEmptyPlayback = errors.New("红果 mobileV5 播放接口返回空包")

// hongguoMobileV5Endpoint 是 mobileV5 的一个候选端点；preload 端点用当前 App
// 参数与 gzip body，player 端点用播放参数。
type hongguoMobileV5Endpoint struct {
	key     string
	host    string
	preload bool
}

func hongguoMobileV5Endpoints() []hongguoMobileV5Endpoint {
	return []hongguoMobileV5Endpoint{
		{key: "v5-a", host: hongguoMobileV5BaseURL},
		{key: "v5-b", host: hongguoMobileV5FallbackURL},
		{key: "preload-reading", host: "https://reading.snssdk.com", preload: true},
		{key: "preload-b", host: hongguoMobileV5FallbackURL, preload: true},
	}
}

func hongguoMobileV5Payload(videoID, contentType string, settings *hongguoPlaybackSettings, osPlayer bool) map[string]any {
	deviceLevel := settings.deviceLevel()
	useOSPlayer := false
	if osPlayer {
		deviceLevel, useOSPlayer = 0, true
	}
	return map[string]any{
		"biz_param": map[string]any{
			"detail_page_version":       0,
			"device_level":              deviceLevel,
			"disable_digg_stat":         false,
			"disable_video_relate_book": false,
			"need_all_video_definition": true,
			"need_mp4_align":            false,
			"use_os_player":             useOSPlayer,
			"use_server_dns":            false,
			"video_platform":            1024,
		},
		"dr_scene":           "player",
		"mixed_video_id_map": map[string]any{contentType: []string{videoID}},
	}
}

func hongguoMobileV5Pairs(deviceID, installID string, settings *hongguoPlaybackSettings) []hongguoPlaybackV5Pair {
	versionCode, versionName := settings.versionCode(), settings.versionName()
	return []hongguoPlaybackV5Pair{
		{Key: "aid", Value: "8662"},
		{Key: "app_name", Value: "novelread"},
		{Key: "version_code", Value: versionCode},
		{Key: "version_name", Value: versionName},
		{Key: "manifest_version_code", Value: versionCode},
		{Key: "channel", Value: hongguoMobileV5Channel},
		{Key: "device_platform", Value: "android"},
		{Key: "device_type", Value: hongguoMobileV5DeviceType},
		{Key: "os_version", Value: hongguoMobileV5OSVersion},
		{Key: "update_version_code", Value: versionCode},
		{Key: "iid", Value: installID},
		{Key: "cdid", Value: uuidLike()},
		{Key: "device_id", Value: deviceID},
	}
}

// hongguoMobileV5Pass 是一次端点扫描的结果：媒体、首个错误、是否只拿到解不了的
// 编码，以及模型里带来的 fallback_api 地址。
type hongguoMobileV5Pass struct {
	media        providerMedia
	err          error
	undecodable  bool
	fallbackURLs []string
}

func (downloader *Downloader) runHongguoMobileV5Pass(ctx context.Context, deviceID, installID, videoID, contentType string, settings *hongguoPlaybackSettings, osPlayer bool) hongguoMobileV5Pass {
	client := downloader.hongguoClient()
	endpoints := hongguoMobileV5Endpoints()
	byKey := make(map[string]hongguoMobileV5Endpoint, len(endpoints))
	keys := make([]string, 0, len(endpoints))
	for _, endpoint := range endpoints {
		byKey[endpoint.key] = endpoint
		keys = append(keys, endpoint.key)
	}
	client.mu.Lock()
	order := client.orderHongguoPlaybackRoutes(keys, time.Now())
	client.mu.Unlock()

	pass := hongguoMobileV5Pass{}
	for _, key := range order {
		if err := ctx.Err(); err != nil {
			pass.err = err
			return pass
		}
		endpoint := byKey[key]
		requestURL, headers, body, signErr := downloader.hongguoMobileV5EndpointRequest(deviceID, installID, videoID, contentType, settings, endpoint, osPlayer)
		if signErr != nil {
			client.mu.Lock()
			client.noteHongguoPlaybackRoute(key, false, time.Now())
			client.mu.Unlock()
			if pass.err == nil {
				pass.err = signErr
			}
			continue
		}
		result, err := downloader.hongguoMobileV5Request(ctx, requestURL, headers, body)
		if err != nil {
			client.mu.Lock()
			client.noteHongguoPlaybackRoute(key, errors.Is(err, errHongguoEmptyPlayback), time.Now())
			client.mu.Unlock()
			if pass.err == nil {
				pass.err = err
			}
			continue
		}
		media, mediaErr, fallbackURL := hongguoAppMediaFromResultEx(result, videoID)
		client.mu.Lock()
		if mediaErr == nil {
			client.clearHongguoPlaybackRoute(key)
		} else {
			client.noteHongguoPlaybackRoute(key, false, time.Now())
		}
		client.mu.Unlock()
		if mediaErr == nil {
			pass.media = media
			return pass
		}
		if errors.Is(mediaErr, errHongguoUndecodable) {
			pass.undecodable = true
			if fallbackURL != "" && !slices.Contains(pass.fallbackURLs, fallbackURL) {
				pass.fallbackURLs = append(pass.fallbackURLs, fallbackURL)
			}
			continue
		}
		if pass.err == nil {
			pass.err = mediaErr
		}
	}
	if pass.err == nil && pass.media.URL == "" && pass.undecodable {
		pass.err = errHongguoUndecodable
	}
	return pass
}

func (downloader *Downloader) hongguoMobileV5EndpointRequest(deviceID, installID, videoID, contentType string, settings *hongguoPlaybackSettings, endpoint hongguoMobileV5Endpoint, osPlayer bool) (string, http.Header, []byte, error) {
	var (
		pairs []hongguoPlaybackV5Pair
		path  string
		body  []byte
		err   error
	)
	if endpoint.preload {
		path = hongguoMobileV5PreloadPath
		pairs = hongguoMobileV5CurrentAppPairs(deviceID, installID, settings)
		body, err = json.Marshal(hongguoMobileV5PreloadPayload(videoID, contentType))
		if err != nil {
			return "", nil, nil, err
		}
		body, err = hongguoMobileV5Gzip(body)
		if err != nil {
			return "", nil, nil, err
		}
	} else {
		path = hongguoMobileV5PlayerPath
		pairs = hongguoMobileV5Pairs(deviceID, installID, settings)
		body, err = json.Marshal(hongguoMobileV5Payload(videoID, contentType, settings, osPlayer))
		if err != nil {
			return "", nil, nil, err
		}
	}
	requestURL, headers, err := hongguoPlaybackV5SignerDefault().signJS(endpoint.host+path, pairs, body, time.Now())
	if err != nil {
		return "", nil, nil, err
	}
	if endpoint.preload {
		headers.Set("Content-Encoding", "gzip")
		headers.Set("Accept", "application/json")
		headers.Set("User-Agent", "okhttp/4.12.0")
	}
	return requestURL, headers, body, nil
}

func (downloader *Downloader) resolveHongguoMobileV5Media(ctx context.Context, videoID, contentType string) (providerMedia, error) {
	deviceID, installID, err := downloader.ensureHongguoMobileV5Device(ctx)
	if err != nil {
		return providerMedia{}, err
	}
	settings := downloader.hongguoPlaybackSettings()
	pass := downloader.runHongguoMobileV5Pass(ctx, deviceID, installID, videoID, contentType, settings, false)
	if pass.err == nil {
		return pass.media, nil
	}
	if pass.undecodable {
		// 端点都只回了系统解不了的编码（bytevc2）：先按 OS 播放器兼容参数再要一次，
		// 仍解不了就试模型自带的 fallback_api（字节 VOD，codec_type=3）。
		compat := downloader.runHongguoMobileV5Pass(ctx, deviceID, installID, videoID, contentType, settings, true)
		if compat.err == nil {
			return compat.media, nil
		}
		urls := slices.Clone(pass.fallbackURLs)
		urls = append(urls, compat.fallbackURLs...)
		for _, rawURL := range urls {
			if media, apiErr := downloader.resolveHongguoFallbackAPI(ctx, rawURL, videoID); apiErr == nil {
				return media, nil
			}
		}
	}
	return providerMedia{}, fmt.Errorf("红果 mobileV5 播放失败: %w", pass.err)
}

// resolveHongguoFallbackAPI 查询模型里的 fallback_api（字节 VOD fplay），
// 带上 codec_type=3 要 bytevc1/HEVC 流；地址只认已知 CDN 域名。
func (downloader *Downloader) resolveHongguoFallbackAPI(ctx context.Context, rawURL, videoID string) (providerMedia, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !hongguoFallbackAPIAllowed(parsed) {
		return providerMedia{}, errors.New("红果备用取流地址无效")
	}
	query := parsed.Query()
	query.Set("codec_type", "3")
	parsed.RawQuery = query.Encode()
	body, err := downloader.fetchProviderText(ctx, parsed.String(), hongguoBaseURL+"/")
	if err != nil {
		return providerMedia{}, err
	}
	var env struct {
		VideoInfo struct {
			Data json.RawMessage `json:"data"`
		} `json:"video_info"`
	}
	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&env); err != nil {
		return providerMedia{}, errors.New("红果备用取流返回格式异常")
	}
	model, ok := hongguoModelObject(env.VideoInfo.Data)
	if !ok {
		return providerMedia{}, errors.New("红果备用取流没有返回播放模型")
	}
	return selectHongguoAppMedia(model)
}

func hongguoFallbackAPIAllowed(parsed *url.URL) bool {
	if parsed == nil || parsed.Host == "" || !strings.EqualFold(parsed.Scheme, "https") {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	for _, suffix := range []string{".snssdk.com", ".fqnovel.com", ".fqnovelpic.com", ".bytedance.com", ".bytevcloudapi.com", ".toutiaoapi.com", ".qznovelvod.com"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func hongguoModelObject(raw json.RawMessage) (map[string]any, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false
	}
	if trimmed[0] == '"' {
		var encoded string
		if err := json.Unmarshal(trimmed, &encoded); err != nil {
			return nil, false
		}
		if decoded, err := decodeHongguoBase64(encoded); err == nil && len(decoded) > 0 {
			encoded = string(decoded)
		}
		trimmed = bytes.TrimSpace([]byte(encoded))
	}
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	var model map[string]any
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&model); err != nil || len(model) == 0 {
		return nil, false
	}
	return model, true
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
		return nil, errHongguoEmptyPlayback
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

func hongguoMobileV5CurrentAppPairs(deviceID, installID string, settings *hongguoPlaybackSettings) []hongguoPlaybackV5Pair {
	versionCode, versionName := settings.versionCode(), settings.versionName()
	return []hongguoPlaybackV5Pair{
		{Key: "aid", Value: "8662"},
		{Key: "app_name", Value: "novelread"},
		{Key: "version_code", Value: versionCode},
		{Key: "version_name", Value: versionName},
		{Key: "manifest_version_code", Value: versionCode},
		{Key: "update_version_code", Value: versionCode},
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
	var output bytes.Buffer
	writer := gzip.NewWriter(&output)
	if _, err := writer.Write(body); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
