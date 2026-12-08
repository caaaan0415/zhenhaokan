package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const hongguoMobileV5AppUserAgent = "com.phoenix.read/74532 (Linux; U; Android 16; zh_CN; 25053RT47C; Build/BP2A.250605.031.A3; Cronet/TTNetVersion:04657795 2026-01-23 QuicVersion:c67e9834 2025-09-08)"

func (downloader *Downloader) ensureHongguoMobileV5Device(ctx context.Context) (string, string, error) {
	client := downloader.hongguoClient()
	client.mu.Lock()
	if client.state.PlaybackRegistered && hongguoNumericID.MatchString(client.state.PlaybackDeviceID) && hongguoNumericID.MatchString(client.state.PlaybackInstallID) {
		deviceID, installID := client.state.PlaybackDeviceID, client.state.PlaybackInstallID
		client.mu.Unlock()
		return deviceID, installID, nil
	}
	paused := client.playbackPausedUntil
	client.mu.Unlock()
	if time.Now().Before(paused) {
		return "", "", errors.New("红果 mobileV5 设备注册暂不可用")
	}
	deviceID, installID, err := downloader.registerHongguoMobileV5Device(ctx)
	if err != nil {
		client.mu.Lock()
		client.playbackPausedUntil = time.Now().Add(hongguoDeviceRegisterPause)
		client.mu.Unlock()
		return "", "", err
	}
	client.mu.Lock()
	client.state.PlaybackDeviceID = deviceID
	client.state.PlaybackInstallID = installID
	client.state.PlaybackRegistered = true
	client.mu.Unlock()
	return deviceID, installID, nil
}

func hongguoMobileV5RegisterQuery(cdid, openUDID string, now time.Time) url.Values {
	query := hongguoAppQuery("", "")
	query.Del("device_id")
	query.Del("iid")
	query.Set("version_code", hongguoMobileV5VersionCode)
	query.Set("version_name", hongguoMobileV5VersionName)
	query.Set("manifest_version_code", hongguoMobileV5VersionCode)
	query.Set("update_version_code", hongguoMobileV5VersionCode)
	query.Set("channel", "update_64")
	query.Set("device_type", "25053RT47C")
	query.Set("device_brand", "Redmi")
	query.Set("os_version", "16")
	query.Set("os_api", "36")
	query.Set("resolution", "1280*2772")
	query.Set("dpi", "520")
	query.Set("cdid", cdid)
	query.Set("openudid", openUDID)
	query.Set("req_id", uuidLike())
	query.Set("_rticket", strconv.FormatInt(now.UnixMilli(), 10))
	return query
}

func (downloader *Downloader) registerHongguoMobileV5Device(ctx context.Context) (string, string, error) {
	now := time.Now()
	cdid, openUDID := uuidLike(), randomHex(8)
	header := map[string]any{
		"display_name": "红果免费短剧", "aid": 8662, "app_version": hongguoMobileV5VersionName, "version_code": 74532,
		"manifest_version_code": 74532, "update_version_code": 74532, "channel": "update_64", "package": "com.phoenix.read",
		"app_language": "zh", "os": "Android", "os_version": "16", "os_api": 36, "device_model": "25053RT47C",
		"device_brand": "Redmi", "device_manufacturer": "Xiaomi", "cpu_abi": "arm64-v8a", "density_dpi": 520,
		"display_density": "xxhdpi", "resolution": "2772x1280", "language": "zh", "timezone": 8, "access": "wifi",
		"openudid": openUDID, "clientudid": uuidLike(), "cdid": cdid,
		"region": "CN", "tz_name": "Asia/Shanghai", "tz_offset": 28800, "sim_region": "cn", "device_platform": "android",
		"not_request_sender": 0, "is_system_app": 0, "sdk_flavor": "china", "rom": "OS2.0", "rom_version": "BP2A.250605.031.A3",
	}
	body, err := json.Marshal(map[string]any{"magic_tag": "ss_app_log", "header": header, "_gen_time": now.UnixMilli()})
	if err != nil {
		return "", "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, hongguoDeviceRegisterURL, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	query := hongguoMobileV5RegisterQuery(cdid, openUDID, now)
	request.URL.RawQuery = query.Encode()
	request.Header.Set("User-Agent", hongguoMobileV5AppUserAgent)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	response, err := downloader.doPreparedCatalogRequest(request, 20*time.Second, nil)
	if err != nil {
		return "", "", err
	}
	content, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	response.Body.Close()
	if readErr != nil {
		return "", "", readErr
	}
	if response.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("红果 mobileV5 设备注册 HTTP %d", response.StatusCode)
	}
	if len(content) == 0 {
		return "", "", errors.New("红果 mobileV5 设备注册返回空包")
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return "", "", errors.New("红果 mobileV5 设备注册返回格式异常")
	}
	deviceID := mapString(result, "device_id_str", "device_id")
	installID := mapString(result, "install_id_str", "install_id")
	if !hongguoNumericID.MatchString(deviceID) || !hongguoNumericID.MatchString(installID) || deviceID == "0" || installID == "0" {
		return "", "", errors.New("红果 mobileV5 设备注册未返回设备号")
	}
	return deviceID, installID, nil
}
