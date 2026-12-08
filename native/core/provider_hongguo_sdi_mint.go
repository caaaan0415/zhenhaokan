package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const (
	hongguoSDITokenURL        = "https://mssdk.zijieapi.com/sdi/get_token"
	hongguoSDITokenRetryDelay = 2 * time.Second
)

var (
	hongguoSDIMintMu       sync.Mutex
	hongguoSDILastMintAt   time.Time
	hongguoSDIMintCooldown = 20 * time.Second
)

// hongguoSDITokenQuery 复刻参考程序换发 token 时的 query。实测服务端只看请求体，
// query/头都不参与判定，这里仍按真机形态带上，避免以后服务端收紧时被拒。
func hongguoSDITokenQuery(deviceID, installID, cdid string, now time.Time) url.Values {
	query := url.Values{
		"lc_id": {"646637794"}, "platform": {"android"}, "device_platform": {"android"},
		"sdk_ver": {"v04.10.03-ml-android"}, "sdk_ver_code": {"67764992"}, "app_ver": {"7.4.3.32"},
		"version_code": {"74332"}, "aid": {"8662"}, "sdkid": {""}, "subaid": {""},
		"iid": {installID}, "did": {deviceID}, "bd_did": {""},
		"client_type": {"inhouse"}, "region_type": {"ml"}, "mode": {"2"},
		"full_update_version_code": {"74332"}, "os": {"android"}, "ssmix": {"a"},
		"_rticket": {strconv.FormatInt(now.UnixMilli(), 10)},
		"cdid":     {cdid}, "channel": {"update_64"}, "app_name": {"novelread"},
		"version_name": {"7.4.3.32"}, "manifest_version_code": {"74332"}, "update_version_code": {"74332"},
		"resolution": {"1200*2670"}, "dpi": {"460"}, "device_type": {"23127PN0CC"}, "device_brand": {"xiaomi"},
		"language": {"zh"}, "os_api": {"34"}, "os_version": {"14"}, "ac": {"wifi"}, "host_abi": {"arm64-v8a"},
		"dragon_device_type": {"phone"}, "pv_player": {"74332"}, "compliance_status": {"0"},
		"need_personal_recommend": {"1"}, "player_so_load": {"1"}, "is_android_pad_screen": {"0"},
		"rom_version": {"UKQ1.230804.001"}, "device_id": {deviceID}, "klink_egdi": {""},
	}
	return query
}

// hongguoMintSDIToken 用当前设备身份向 mssdk 换发一枚 SDI token。
func (downloader *Downloader) hongguoMintSDIToken(ctx context.Context) (string, error) {
	client := downloader.hongguoClient()
	client.mu.Lock()
	deviceID, installID, cdid := client.state.DeviceID, client.state.InstallID, client.state.CDID
	client.mu.Unlock()
	if deviceID == "" || installID == "" {
		return "", errors.New("红果 SDI：设备身份未就绪")
	}
	body := hongguoSDIMintBody(deviceID)
	if len(body) == 0 {
		return "", errors.New("红果 SDI：请求体构造失败")
	}
	now := time.Now()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		hongguoSDITokenURL+"?"+hongguoSDITokenQuery(deviceID, installID, cdid, now).Encode(),
		bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("X-SS-DP", "8662")
	request.Header.Set("User-Agent", hongguoRegisterUserAgent)
	clientHTTP := downloader.client
	if clientHTTP == nil {
		clientHTTP = http.DefaultClient
	}
	response, err := clientHTTP.Do(request)
	if err != nil {
		return "", err
	}
	content, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", errors.New("红果 SDI：换发返回 HTTP " + strconv.Itoa(response.StatusCode))
	}
	token, _ := hongguoSDITokenFromResponse(content)
	if token == "" {
		return "", errors.New("红果 SDI：换发响应无法解析（f3 状态码非成功）")
	}
	hongguoSetSDIToken(token)
	client.mu.Lock()
	client.state.SDIToken = token
	client.mu.Unlock()
	hongguoSDIMintMu.Lock()
	hongguoSDILastMintAt = time.Now()
	hongguoSDIMintMu.Unlock()
	return token, nil
}

// hongguoEnsureSDIToken 保证当前设备有一枚可用的 SDI token：已配置就直接用，
// 缺失或强制刷新时才去换发；带冷却避免每次播放都打一遍换发端点。
func (downloader *Downloader) hongguoEnsureSDIToken(ctx context.Context, force bool) (string, error) {
	if !force {
		if token := hongguoConfiguredSDIToken(); token != "" {
			return token, nil
		}
	}
	if !force {
		hongguoSDIMintMu.Lock()
		last := hongguoSDILastMintAt
		hongguoSDIMintMu.Unlock()
		if !last.IsZero() && time.Since(last) < hongguoSDIMintCooldown {
			if token := hongguoConfiguredSDIToken(); token != "" {
				return token, nil
			}
			return "", errors.New("红果 SDI：换发冷却中")
		}
	}
	var token string
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		token, err = downloader.hongguoMintSDIToken(ctx)
		if err == nil && token != "" {
			return token, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(hongguoSDITokenRetryDelay):
		}
	}
	if err == nil {
		err = errors.New("红果 SDI：换发未返回 token")
	}
	return "", err
}
