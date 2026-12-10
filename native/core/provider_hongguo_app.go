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
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 域名跟随红果 App 实际使用的播放期网关（2026-11 实测：b/c/lf 三域名后端等价，
// 详情/搜索可用；lf 是 App 播放期实际使用的线路）。
const hongguoAppBaseURL = "https://api5-normal-lf.fqnovel.com"

// 2026-12-02 参考程序 1.2.35 实测：播放请求改走 lq 网关，并同时尝试
// player / default 两个取流端点，query 仍是 74332 / 7.4.3.32 / update_64。
// 用现有 Xiaomi 14 身份切到 lq 实测仍能取到 1080p，因此保留旧设备路径，
// 只把主机和 default 兜底跟上。
const hongguoPlaybackBaseURL = "https://api5-normal-lq.fqnovel.com"

// 播放期版本/渠道（参考程序播放请求实测值，不要改回 73932/xiaomi_8662_64）。
const (
	hongguoPlaybackVersionCode = "74332"
	hongguoPlaybackVersionName = "7.4.3.32"
	hongguoPlaybackChannel     = "update_64"
	hongguoPlaybackROMVersion  = "UKQ1.230804.001"
)

const hongguoPlaybackPath = "/novel/player/multi_video_model/player/v1"
const hongguoPlaybackMultiPath = "/novel/player/multi_video_model/v1/"
const hongguoPlaybackDefaultPath = "/novel/player/multi_video_model/default/v1"

const hongguoAppUserAgent = "com.phoenix.read/73532 (Linux; U; Android 16; zh_CN; 25053RT47C; Build/BP2A.250605.031.A3; Cronet/TTNetVersion:04657795 2026-01-23 QuicVersion:c67e9834 2025-09-08)"
const hongguoPlaybackUserAgent = "com.phoenix.read/74332 (Linux; U; Android 14; zh_CN; Xiaomi 14; Build/UKQ1.230804.001; Cronet/TTNetVersion:8d40f833 QuicVersion:462f352c 2026-08-31)"

type hongguoCatalogCursor struct {
	Offset        int       `json:"offset"`
	SessionID     string    `json:"sessionId,omitempty"`
	LastID        string    `json:"lastId,omitempty"`
	PageSignature string    `json:"pageSignature,omitempty"`
	Initialized   bool      `json:"initialized"`
	Exhausted     bool      `json:"exhausted"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type hongguoCatalogState struct {
	Version            int                             `json:"version"`
	DeviceID           string                          `json:"deviceId"`
	InstallID          string                          `json:"installId"`
	DeviceToken        string                          `json:"deviceToken,omitempty"`
	TTReq              string                          `json:"ttReq,omitempty"`
	StoreRegion        string                          `json:"storeRegion,omitempty"`
	StoreRegionSrc     string                          `json:"storeRegionSrc,omitempty"`
	CDID               string                          `json:"cdid,omitempty"`
	OpenUDID           string                          `json:"openudid,omitempty"`
	SDIToken           string                          `json:"sdiToken,omitempty"`
	Registered         bool                            `json:"registered,omitempty"`
	PlaybackDeviceID   string                          `json:"playbackDeviceId,omitempty"`
	PlaybackInstallID  string                          `json:"playbackInstallId,omitempty"`
	PlaybackRegistered bool                            `json:"playbackRegistered,omitempty"`
	Feeds              map[string]hongguoCatalogCursor `json:"feeds"`
}

type hongguoAppClient struct {
	mu                  sync.Mutex
	catalogMu           sync.Mutex
	deviceMu            sync.Mutex
	registerPausedUntil time.Time
	playbackPausedUntil time.Time
	baseURL             string
	state               hongguoCatalogState
	details             map[string]hongguoDetailEntry
	pending             map[string]*hongguoDetailCall
	searches            map[string]hongguoSearchEntry
	searchPending       map[string]*hongguoSearchCall
	searchIDs           map[string]string
	suggestions         map[string]hongguoSuggestionEntry
	suggestPending      map[string]*hongguoSuggestionCall
	danmaku             map[string]hongguoDanmakuCacheEntry
	danmakuPending      map[string]*hongguoDanmakuCall
	account             hongguoAccount
	qrToken             string
	// seed 来自 hongguo-device.json / HG_* 环境变量：给了就以它为准，
	// 磁盘上的旧设备身份不再覆盖（否则第一次启动后就被写回旧设备）。
	seed    hongguoDeviceSeed
	hasSeed bool
}

// hongguoDeviceSeed 是放在 App 数据目录里的设备身份配置（可选文件
// `hongguo-device.json`）。服务端换发不可用时，用它把一台已注册设备的身份与
// token 灌进来做验收；字段全部可选，环境变量优先级更高。
type hongguoDeviceSeed struct {
	DeviceID    string `json:"deviceId"`
	InstallID   string `json:"installId"`
	CDID        string `json:"cdid"`
	DeviceToken string `json:"deviceToken"`
	TTReq       string `json:"ttreq"`
	StoreRegion string `json:"storeRegion"`
	SDIToken    string `json:"sdiToken"`
}

func hongguoLoadDeviceSeed(directory string) hongguoDeviceSeed {
	var seed hongguoDeviceSeed
	if directory == "" {
		return seed
	}
	raw, err := os.ReadFile(filepath.Join(directory, "hongguo-device.json"))
	if err != nil || len(raw) > 8192 {
		return hongguoDeviceSeed{}
	}
	if err := json.Unmarshal(raw, &seed); err != nil {
		return hongguoDeviceSeed{}
	}
	return seed
}

func hongguoPick(envKey, fileValue string) string {
	if v := os.Getenv(envKey); v != "" {
		return v
	}
	return fileValue
}

func (downloader *Downloader) hongguoClient() *hongguoAppClient {
	downloader.hongguoOnce.Do(func() {
		// 设备身份/派生 token 都可以由外部提供：桌面端调试时用真实设备身份跑通整条链，
		// 服务端换发不可用时不至于只能停在 200 空包。见 README「红果取流备忘」。
		seedFile := hongguoLoadDeviceSeed(downloader.cfg.dataDir)
		deviceID := hongguoPick("HG_DEVICE_ID", seedFile.DeviceID)
		if deviceID == "" {
			deviceID = newHongguoDeviceID()
		}
		installID := hongguoPick("HG_INSTALL_ID", seedFile.InstallID)
		if installID == "" {
			installID = newHongguoDeviceID()
		}
		cdid := hongguoPick("HG_CDID", seedFile.CDID)
		if cdid == "" {
			cdid = uuidLike()
		}
		deviceToken := hongguoPick("HG_DEVICE_TOKEN", seedFile.DeviceToken)
		ttReq := hongguoPick("HG_TTREQ", seedFile.TTReq)
		storeRegion := hongguoPick("HG_STORE_REGION", seedFile.StoreRegion)
		sdiToken := hongguoPick("HG_SDI_TOKEN", seedFile.SDIToken)
		if sdiToken != "" {
			hongguoSetSDIToken(sdiToken)
		}
		// 用外部设备身份启动时，设备注册结果也必须一起给，否则运行时会拿这台
		// 身份再去注册一台新设备、把 id 覆盖掉。见 README「红果取流备忘」。
		seeded := hongguoCatalogState{Version: 1, DeviceID: deviceID, InstallID: installID,
			CDID: cdid, SDIToken: sdiToken, OpenUDID: randomHex(8), Feeds: map[string]hongguoCatalogCursor{}}
		if deviceID != "" && (deviceToken != "" || ttReq != "") {
			seeded.DeviceToken = deviceToken
			seeded.TTReq = ttReq
			seeded.StoreRegion = storeRegion
			seeded.Registered = deviceToken != "" && ttReq != ""
		}
		seedActive := deviceToken != "" || ttReq != "" || sdiToken != "" || os.Getenv("HG_DEVICE_ID") != "" || seedFile.DeviceID != ""
		downloader.hongguo = &hongguoAppClient{
			baseURL: hongguoAppBaseURL,
			state:   seeded,
			seed: hongguoDeviceSeed{DeviceID: deviceID, InstallID: installID, CDID: cdid,
				DeviceToken: deviceToken, TTReq: ttReq, StoreRegion: storeRegion, SDIToken: sdiToken},
			hasSeed: seedActive,
			details: map[string]hongguoDetailEntry{}, pending: map[string]*hongguoDetailCall{},
			searches: map[string]hongguoSearchEntry{}, searchPending: map[string]*hongguoSearchCall{}, searchIDs: map[string]string{},
			suggestions: map[string]hongguoSuggestionEntry{}, suggestPending: map[string]*hongguoSuggestionCall{},
		}
	})
	return downloader.hongguo
}

func cloneHongguoCatalogState(state *hongguoCatalogState) *hongguoCatalogState {
	if state == nil {
		return nil
	}
	cloned := *state
	cloned.Feeds = make(map[string]hongguoCatalogCursor, len(state.Feeds))
	for name, cursor := range state.Feeds {
		cloned.Feeds[name] = cursor
	}
	return &cloned
}

func (downloader *Downloader) restoreHongguoCatalog(state *hongguoCatalogState) {
	if state == nil || state.Version != 1 || !hongguoNumericID.MatchString(state.DeviceID) || !hongguoNumericID.MatchString(state.InstallID) {
		return
	}
	cloned := cloneHongguoCatalogState(state)
	if len(cloned.DeviceToken) > 1024 || len(cloned.TTReq) > 1024 || len(cloned.StoreRegion) > 64 || len(cloned.StoreRegionSrc) > 64 || len(cloned.CDID) > 128 || len(cloned.OpenUDID) > 128 {
		return
	}
	if len(cloned.SDIToken) > 128 {
		cloned.SDIToken = ""
	}
	if cloned.PlaybackDeviceID != "" && (!hongguoNumericID.MatchString(cloned.PlaybackDeviceID) || len(cloned.PlaybackDeviceID) > 32) {
		cloned.PlaybackDeviceID = ""
	}
	if cloned.PlaybackInstallID != "" && (!hongguoNumericID.MatchString(cloned.PlaybackInstallID) || len(cloned.PlaybackInstallID) > 32) {
		cloned.PlaybackInstallID = ""
	}
	if cloned.PlaybackDeviceID == "" || cloned.PlaybackInstallID == "" {
		cloned.PlaybackRegistered = false
	}
	for name, cursor := range cloned.Feeds {
		known := false
		for _, genre := range hongguoAppGenres {
			known = known || name == genre.key || name == "category:"+genre.key
		}
		if !known || !cursor.Initialized || cursor.Offset < 0 || cursor.Offset > 1_000_000 || len(cursor.SessionID) > 4096 || len(cursor.LastID) > 256 || len(cursor.PageSignature) > 64 {
			delete(cloned.Feeds, name)
		}
	}
	client := downloader.hongguoClient()
	client.catalogMu.Lock()
	defer client.catalogMu.Unlock()
	client.mu.Lock()
	defer client.mu.Unlock()
	if len(client.state.Feeds) == 0 {
		client.state = *cloned
	}
	if client.hasSeed {
		seed := client.seed
		client.state.DeviceID = seed.DeviceID
		client.state.InstallID = seed.InstallID
		client.state.CDID = seed.CDID
		client.state.DeviceToken = seed.DeviceToken
		client.state.TTReq = seed.TTReq
		client.state.StoreRegion = seed.StoreRegion
		// SDI token 现在能自己换发，seed 没给就不要拿空值把已换到的 token 抹掉。
		if seed.SDIToken != "" || client.state.SDIToken == "" {
			client.state.SDIToken = seed.SDIToken
		}
		client.state.Registered = seed.DeviceToken != "" && seed.TTReq != ""
	}
	hongguoSetSDIToken(client.state.SDIToken)
}

func (downloader *Downloader) hongguoCatalogSnapshot() *hongguoCatalogState {
	client := downloader.hongguoClient()
	client.mu.Lock()
	defer client.mu.Unlock()
	return cloneHongguoCatalogState(&client.state)
}

func hongguoCatalogInitialized(state *hongguoCatalogState) bool {
	if state != nil && state.Version == 1 {
		for _, cursor := range state.Feeds {
			if cursor.Initialized {
				return true
			}
		}
	}
	return false
}

func hongguoCatalogHasMore(state *hongguoCatalogState) bool {
	for _, genre := range hongguoAppGenres {
		if state == nil || !state.Feeds[genre.key].Exhausted {
			return true
		}
	}
	return false
}

func hongguoAppQuery(deviceID, installID string) url.Values {
	return url.Values{
		"aid": {"8662"}, "app_name": {"novelread"}, "version_code": {"73532"}, "version_name": {"7.3.5.32"},
		"manifest_version_code": {"73532"}, "update_version_code": {"73532"}, "channel": {"update_64"},
		"device_platform": {"android"}, "os": {"android"}, "ssmix": {"a"}, "device_type": {"25053RT47C"},
		"device_brand": {"Redmi"}, "language": {"zh"}, "os_api": {"36"}, "os_version": {"16"},
		"resolution": {"1200*2670"}, "dpi": {"460"}, "ac": {"wifi"}, "device_id": {deviceID}, "iid": {installID},
	}
}

// hongguoEmptyPlaybackHint 在播放端点返回空包时给出更准确的解释：配了设备 SDI token
// 还空包，几乎一定是 token 过期或与当前设备不匹配（token 是设备绑定的，换设备没用）。
func hongguoEmptyPlaybackHint(path string) error {
	if !isHongguoPlaybackPath(path) || hongguoConfiguredSDIToken() == "" {
		return nil
	}
	return errors.New("红果播放接口拒绝：SDI token 已过期或与当前设备不匹配，" +
		"自动换发也未成功，请稍后重试或运行 scripts/set_hongguo_device.py --from-reference 兜底")
}

func hongguoRequestUsesRegisteredDevice(path string) bool {
	return path == "/novel/player/video_detail/v1/" || path == "/novel/player/video_model/v1/" || path == hongguoPlaybackPath || path == hongguoPlaybackMultiPath || path == hongguoPlaybackDefaultPath || path == hongguoSearchTabPath || path == "/reading/distribution/category/landpage/v1/" || path == hongguoPersonalPath || path == hongguoBookmallCellPath || path == hongguoPlanPath
}

func (downloader *Downloader) hongguoAppRequest(ctx context.Context, method, path string, extra url.Values, payload any) (map[string]any, error) {
	client := downloader.hongguoClient()
	comment, _ := ctx.Value(hongguoCommentKey{}).(bool)
	registeredDevice := !comment && hongguoRequestUsesRegisteredDevice(path)
	var registerErr error
	if registeredDevice {
		registerErr = downloader.ensureHongguoDevice(ctx, "")
	}
	if isHongguoPlaybackPath(path) && hongguoConfiguredSDIToken() == "" {
		// 设备就绪后自己换发 SDI token；失败不阻断请求，播放端点会再报清楚。
		_, _ = downloader.hongguoEnsureSDIToken(ctx, false)
	}
	client.mu.Lock()
	base, deviceID, installID := client.baseURL, client.state.DeviceID, client.state.InstallID
	deviceToken, ttReq := client.state.DeviceToken, client.state.TTReq
	storeRegion, storeRegionSrc := client.state.StoreRegion, client.state.StoreRegionSrc
	cdid := client.state.CDID
	client.mu.Unlock()
	query := hongguoAppQuery(deviceID, installID)
	if strings.Contains(path, "video_model") {
		query.Set("version_code", hongguoPlaybackVersionCode)
		query.Set("version_name", hongguoPlaybackVersionName)
		query.Set("manifest_version_code", hongguoPlaybackVersionCode)
		query.Set("update_version_code", hongguoPlaybackVersionCode)
		query.Set("channel", hongguoPlaybackChannel)
		query.Set("device_type", hongguoRegisterDeviceType)
		query.Set("device_brand", hongguoRegisterDeviceBrand)
		query.Set("os_version", hongguoRegisterOSVersion)
		query.Set("os_api", hongguoRegisterOSAPI)
		query.Set("resolution", hongguoRegisterResolution)
		query.Set("dpi", hongguoRegisterDPI)
	}
	if isHongguoPlaybackPath(path) {
		if cdid != "" {
			query.Set("cdid", cdid)
		}
		query.Set("dragon_device_type", "phone")
		query.Set("host_abi", "arm64-v8a")
		query.Set("is_android_pad_screen", "0")
		query.Set("player_so_load", "1")
		query.Set("pv_player", hongguoPlaybackVersionCode)
		query.Set("rom_version", hongguoPlaybackROMVersion)
		query.Set("klink_egdi", "")
	}
	for key, values := range extra {
		query[key] = append([]string(nil), values...)
	}
	var body []byte
	var err error
	if payload != nil {
		body, err = json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		if isHongguoPlaybackPath(path) {
			var compressed bytes.Buffer
			writer, gzipErr := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
			if gzipErr != nil {
				return nil, gzipErr
			}
			if _, gzipErr = writer.Write(body); gzipErr != nil {
				return nil, gzipErr
			}
			if gzipErr = writer.Close(); gzipErr != nil {
				return nil, gzipErr
			}
			body = compressed.Bytes()
		}
	}
	attempts := downloader.cfg.Retries
	if attempts < 1 {
		attempts = 1
	}
	if !registeredDevice && attempts < 3 {
		attempts = 3
	}
	if attempts > 3 {
		attempts = 3
	}
	var lastErr error
	rotations := 0
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt) * time.Second):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		requestBase := base
		if isHongguoPlaybackPath(path) {
			requestBase = hongguoPlaybackBaseURL
		}
		request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(requestBase, "/")+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		if isHongguoPlaybackPath(path) {
			request.Header.Set("User-Agent", hongguoPlaybackUserAgent)
			request.Header.Set("LC", "101")
			request.Header.Set("Passport-SDK-Version", "5051452")
			request.Header.Set("X-VC-BDTuring-SDK-Version", "4.0.3.cn")
			request.Header.Set("X-SS-DP", "8662")
			request.Header.Set("X-TT-Store-Region", firstNonEmpty(storeRegion, "cn"))
			request.Header.Set("X-TT-Store-Region-Src", firstNonEmpty(storeRegionSrc, "uid"))
			if deviceToken != "" {
				request.Header.Set("X-TT-DT", deviceToken)
			}
			csrf, csrfDefault, sessionCookies := downloader.hongguoSessionCookies()
			cookies := []string{"passport_csrf_token=" + csrf, "passport_csrf_token_default=" + csrfDefault}
			cookies = append(cookies, sessionCookies...)
			if storeRegion != "" {
				cookies = append(cookies, "store-region="+storeRegion)
			}
			if storeRegionSrc != "" {
				cookies = append(cookies, "store-region-src="+storeRegionSrc)
			}
			if installID != "" {
				cookies = append(cookies, "install_id="+installID)
			}
			if ttReq != "" {
				cookies = append(cookies, "ttreq="+ttReq)
			}
			request.Header.Set("Cookie", strings.Join(cookies, "; "))
		} else {
			request.Header.Set("User-Agent", hongguoAppUserAgent)
		}
		request.Header.Set("Accept", "application/json")
		request.Header.Set("X-XS-From-Web", "0")
		request.Header.Set("Sdk-Version", "2")
		var commentNonce hongguoCommentNonce
		if comment {
			commentNonce, err = newHongguoCommentNonce()
			if err != nil {
				return nil, errors.New("无法准备红果文字请求")
			}
			request.Header.Set("Comment-Source", "601")
			request.Header.Set("Server-Channel", "1000")
		}
		if payload != nil {
			request.Header.Set("Content-Type", "application/json; charset=utf-8")
			if isHongguoPlaybackPath(path) {
				request.Header.Set("Content-Encoding", "gzip")
				request.Header.Set("Accept", "application/json; charset=utf-8,application/x-protobuf")
			}
		}
		response, err := downloader.doPreparedCatalogRequest(request, 20*time.Second, func(prepared *http.Request) {
			now := time.Now()
			query.Set("_rticket", strconv.FormatInt(now.UnixMilli(), 10))
			raw := query.Encode()
			if registeredDevice && !isHongguoPlaybackPath(path) {
				// 官方 App 的 API query 末尾固定追加 ts=<stamp>；签名和 Medusa 都用这条原始 query。
				raw += "&ts=" + strconv.FormatUint(uint64(now.Unix()), 10)
			}
			prepared.URL.RawQuery = raw
			if comment {
				signHongguoCommentRequest(prepared, commentNonce, now)
			} else if registeredDevice {
				signHongguoRegisteredRequest(prepared, body, now)
			} else {
				signHongguoPlayerRequest(prepared, body, now, installID)
			}
		})
		if err != nil {
			lastErr = err
			var backoff *requestBackoff
			if errors.As(err, &backoff) || ctx.Err() != nil {
				return nil, err
			}
			continue
		}
		content, readErr := io.ReadAll(io.LimitReader(response.Body, providerMaxBodyBytes+1))
		response.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if response.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("红果 App 接口 HTTP %d", response.StatusCode)
			if response.StatusCode >= 400 && response.StatusCode < 500 {
				return nil, lastErr
			}
			continue
		}
		if len(content) == 0 {
			// 播放端点的空包有两种原因：
			//  1) 配了 SDI token 但 token 过期 / 与当前设备不匹配 —— 这时换设备只会更糟
			//     （token 绑定设备），直接报清楚原因；
			//  2) 没配 token 的旧路径 —— 服务端对取流类接口收了风控，换设备再试。
			if hint := hongguoEmptyPlaybackHint(path); hint != nil {
				// token 过期：自己强制换发一次再重试，换到了就不再换设备（token 绑定设备）。
				if _, mintErr := downloader.hongguoEnsureSDIToken(ctx, true); mintErr == nil {
					if rotations < hongguoDeviceRotations {
						rotations++
						attempt--
						continue
					}
				}
				return nil, hint
			}
			if strings.HasPrefix(path, "/reading/distribution/category/landpage/") {
				lastErr = errors.New("红果推荐接口返回空包")
			} else if strings.HasPrefix(path, "/reading/bookapi/bookmall/") {
				lastErr = errors.New("红果书城接口返回空包")
			} else if path == hongguoPlanPath {
				return nil, errors.New("红果系列接口返回空包")
			} else {
				lastErr = errors.New("红果播放接口已对第三方收紧，此端点不再对当前签名开放")
			}
			if registeredDevice && rotations < hongguoDeviceRotations {
				if registerErr = downloader.ensureHongguoDevice(ctx, deviceID); registerErr == nil {
					rotations++
					deviceID, installID, _ = client.device()
					client.mu.Lock()
					deviceToken, ttReq = client.state.DeviceToken, client.state.TTReq
					storeRegion, storeRegionSrc = client.state.StoreRegion, client.state.StoreRegionSrc
					cdid = client.state.CDID
					client.mu.Unlock()
					query.Set("device_id", deviceID)
					query.Set("iid", installID)
					attempt--
				}
			}
			if registerErr != nil {
				lastErr = fmt.Errorf("红果播放接口已对第三方收紧（设备注册失败：%v）", registerErr)
			}
			continue
		}
		if len(content) > providerMaxBodyBytes {
			return nil, errors.New("红果 App 接口未返回有效数据")
		}
		var result map[string]any
		decoder := json.NewDecoder(bytes.NewReader(content))
		decoder.UseNumber()
		if err := decoder.Decode(&result); err != nil || result == nil {
			return nil, errors.New("红果 App 接口返回格式异常")
		}
		code := firstNonEmpty(mapString(result, "code", "Code", "status_code"), mapString(nestedMap(result, "BaseResp"), "StatusCode"))
		if code != "" && code != "0" {
			return nil, fmt.Errorf("红果 App 接口暂不可用（%s）", truncate(code, 20))
		}
		return result, nil
	}
	return nil, lastErr
}
