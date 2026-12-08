package core

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	hongguoDeviceRegisterURL   = "https://log.snssdk.com/service/2/device_register/"
	hongguoDeviceRotations     = 3
	hongguoDeviceRegisterPause = 10 * time.Minute
	hongguoRegisterVersionCode = "73932"
	hongguoRegisterVersionName = "7.3.9.32"
	hongguoRegisterChannel     = "xiaomi_8662_64"
	hongguoRegisterDeviceType  = "23127PN0CC"
	hongguoRegisterDeviceBrand = "xiaomi"
	hongguoRegisterOSVersion   = "14"
	hongguoRegisterOSAPI       = "34"
	hongguoRegisterResolution  = "1200*2670"
	hongguoRegisterDPI         = "460"
	hongguoRegisterUserAgent   = "com.phoenix.read/73932 (Linux; U; Android 14; zh_CN; Xiaomi 14; Build/UKQ1.230804.001; Cronet/TTNetVersion:8d40f833 2026-03-03 QuicVersion:21ac1950 2025-11-18)"
)

func (client *hongguoAppClient) deviceLocked() (string, string, bool) {
	ready := client.state.Registered && client.state.DeviceToken != "" && client.state.TTReq != ""
	return client.state.DeviceID, client.state.InstallID, ready
}

func (client *hongguoAppClient) device() (string, string, bool) {
	client.mu.Lock()
	defer client.mu.Unlock()
	return client.deviceLocked()
}

func (downloader *Downloader) ensureHongguoDevice(ctx context.Context, rejected string) error {
	client := downloader.hongguoClient()
	settled := func() bool {
		current, _, registered := client.device()
		return rejected == "" && registered || rejected != "" && current != rejected
	}
	if settled() {
		return nil
	}
	client.deviceMu.Lock()
	defer client.deviceMu.Unlock()
	if settled() {
		return nil
	}
	if time.Now().Before(client.registerPausedUntil) {
		return errors.New("红果设备注册暂不可用")
	}
	registration, err := downloader.registerHongguoDevice(ctx)
	if err != nil {
		if ctx.Err() == nil {
			client.registerPausedUntil = time.Now().Add(hongguoDeviceRegisterPause)
		}
		return err
	}
	client.mu.Lock()
	client.state.DeviceID = registration.DeviceID
	client.state.InstallID = registration.InstallID
	client.state.DeviceToken = registration.DeviceToken
	client.state.TTReq = registration.TTReq
	client.state.StoreRegion = registration.StoreRegion
	client.state.StoreRegionSrc = registration.StoreRegionSrc
	if registration.CDID != "" {
		client.state.CDID = registration.CDID
	}
	if registration.OpenUDID != "" {
		client.state.OpenUDID = registration.OpenUDID
	}
	client.state.Registered = true
	client.mu.Unlock()
	return nil
}

type hongguoRegisteredDevice struct {
	DeviceID, InstallID, DeviceToken, TTReq, StoreRegion, StoreRegionSrc, CDID, OpenUDID string
}

func hongguoRegisterQuery(cdid, openUDID string, now time.Time) url.Values {
	query := hongguoAppQuery("", "")
	query.Del("device_id")
	query.Del("iid")
	query.Set("version_code", hongguoRegisterVersionCode)
	query.Set("version_name", hongguoRegisterVersionName)
	query.Set("manifest_version_code", hongguoRegisterVersionCode)
	query.Set("update_version_code", hongguoRegisterVersionCode)
	query.Set("channel", hongguoRegisterChannel)
	query.Set("device_type", hongguoRegisterDeviceType)
	query.Set("device_brand", hongguoRegisterDeviceBrand)
	query.Set("os_version", hongguoRegisterOSVersion)
	query.Set("os_api", hongguoRegisterOSAPI)
	query.Set("resolution", hongguoRegisterResolution)
	query.Set("dpi", hongguoRegisterDPI)
	query.Set("tt_data", "a")
	query.Set("package", "com.phoenix.read")
	query.Set("openudid", openUDID)
	query.Set("cdid", cdid)
	query.Set("host_abi", "arm64-v8a")
	query.Set("cpu_support64", "true")
	query.Set("app_type", "normal")
	query.Set("appTheme", "light")
	query.Set("is_guest_mode", "0")
	query.Set("minor_status", "0")
	query.Set("is_preinstall", "0")
	query.Set("need_personal_recommend", "1")
	query.Set("is_android_pad", "0")
	query.Set("is_android_fold", "0")
	query.Set("use_store_region_cookie", "1")
	query.Set("cronet_version", "04657795")
	query.Set("ttnet_version", "04657795")
	query.Set("req_id", uuidLike())
	query.Set("first_launch_timestamp", strconv.FormatInt(now.Add(-48*time.Hour).Unix(), 10))
	query.Set("last_deeplink_update_version_code", "0")
	sum := md5.Sum([]byte(openUDID))
	query.Set("md", hex.EncodeToString(sum[:8]))
	return query
}

func (downloader *Downloader) registerHongguoDevice(ctx context.Context) (hongguoRegisteredDevice, error) {
	client := downloader.hongguoClient()
	client.mu.Lock()
	cdid, openUDID := client.state.CDID, client.state.OpenUDID
	client.mu.Unlock()
	if cdid == "" {
		cdid = uuidLike()
	}
	if openUDID == "" {
		openUDID = randomHex(8)
	}
	now := time.Now()
	sig := md5.Sum([]byte(cdid))
	sigHash := hex.EncodeToString(sig[:])[:16]
	header := map[string]any{
		"display_name": "红果免费短剧", "aid": 8662, "app_version": hongguoRegisterVersionName, "version_code": 73932,
		"manifest_version_code": 73932, "update_version_code": 73932, "channel": hongguoRegisterChannel, "package": "com.phoenix.read",
		"app_language": "zh", "os": "Android", "os_version": hongguoRegisterOSVersion, "os_api": 34, "device_model": hongguoRegisterDeviceType,
		"device_brand": "Xiaomi", "device_manufacturer": "Xiaomi", "cpu_abi": "arm64-v8a", "density_dpi": 460,
		"display_density": "xxhdpi", "resolution": "1200x2670", "language": "zh", "timezone": 8, "access": "wifi",
		"openudid": openUDID, "clientudid": uuidLike(), "cdid": cdid,
		"region": "CN", "tz_name": "Asia/Shanghai", "tz_offset": 28800, "sim_region": "cn", "device_platform": "android",
		"not_request_sender": 0, "is_system_app": 0, "sdk_flavor": "china", "rom": "OS2.0", "rom_version": "UKQ1.230804.001",
		"sig_hash":               sigHash,
		"apk_first_install_time": now.Add(-48 * time.Hour).UnixMilli(),
		"cronet_version":         "04657795", "ttnet_version": "04657795",
		"is_android_pad": 0, "is_android_fold": 0, "guest_mode": 0,
	}
	plain, err := json.Marshal(map[string]any{"magic_tag": "ss_app_log", "header": header, "_gen_time": now.UnixMilli()})
	if err != nil {
		return hongguoRegisteredDevice{}, err
	}
	body, err := hongguoTTEncrypt(plain)
	if err != nil {
		return hongguoRegisteredDevice{}, err
	}
	query := hongguoRegisterQuery(cdid, openUDID, now)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, hongguoDeviceRegisterURL, bytes.NewReader(body))
	if err != nil {
		return hongguoRegisteredDevice{}, err
	}
	request.Header.Set("User-Agent", hongguoRegisterUserAgent)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Encoding", "gzip")
	request.Header.Set("Content-Type", "application/octet-stream;tt-data=a")
	request.Header.Set("Content-Encoding", "gzip")
	request.Header.Set("log-encode-type", "gzip")
	request.Header.Set("x-tt-request-tag", "t=0;n=1")
	request.Header.Set("passport-sdk-settings", "device_transfer_s_0,device_transfer_ab_1")
	request.Header.Set("passport-sdk-version", "60755")
	request.Header.Set("x-ss-dp", "8662")
	response, err := downloader.doPreparedCatalogRequest(request, 20*time.Second, func(prepared *http.Request) {
		sent := time.Now()
		query.Set("_rticket", strconv.FormatInt(sent.UnixMilli(), 10))
		query.Set("ts", strconv.FormatInt(sent.Unix(), 10))
		prepared.URL.RawQuery = query.Encode()
		signHongguoRegisterRequest(prepared, body, sent)
	})
	if err != nil {
		return hongguoRegisteredDevice{}, err
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	response.Body.Close()
	if err != nil {
		return hongguoRegisteredDevice{}, err
	}
	if response.StatusCode != http.StatusOK {
		return hongguoRegisteredDevice{}, fmt.Errorf("红果设备注册 HTTP %d", response.StatusCode)
	}
	if len(content) >= 2 && content[0] == 0x1f && content[1] == 0x8b {
		content, err = hongguoTTGunzip(content)
		if err != nil {
			return hongguoRegisteredDevice{}, errors.New("红果设备注册返回格式异常")
		}
	}
	if bytes.HasPrefix(content, hongguoTTMagic) {
		content, err = hongguoTTDecrypt(content)
		if err != nil {
			return hongguoRegisteredDevice{}, err
		}
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return hongguoRegisteredDevice{}, errors.New("红果设备注册返回格式异常")
	}
	deviceID, installID := mapString(result, "device_id_str", "device_id"), mapString(result, "install_id_str", "install_id")
	if !hongguoNumericID.MatchString(deviceID) || !hongguoNumericID.MatchString(installID) || deviceID == "0" || installID == "0" {
		return hongguoRegisteredDevice{}, errors.New("红果设备注册未返回设备号")
	}
	registration := hongguoRegisteredDevice{DeviceID: deviceID, InstallID: installID, CDID: cdid, OpenUDID: openUDID,
		DeviceToken: mapString(result, "device_token"), TTReq: mapString(result, "ttreq")}
	for _, raw := range response.Header.Values("Set-Cookie") {
		parts := strings.SplitN(raw, ";", 2)
		kv := strings.SplitN(parts[0], "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "store-region":
			registration.StoreRegion = kv[1]
		case "store-region-src":
			registration.StoreRegionSrc = kv[1]
		case "ttreq":
			registration.TTReq = kv[1]
		}
	}
	return registration, nil
}
