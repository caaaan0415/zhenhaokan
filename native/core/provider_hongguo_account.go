package core

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const hongguoAccountFile = "hongguo-account.json"

const (
	hongguoSendCodePath      = "/passport/mobile/send_code/v1/"
	hongguoSmsLoginPath      = "/passport/mobile/sms_login/"
	hongguoQRPath            = "/passport/web/get_qrcode/"
	hongguoQRPollPath        = "/passport/web/check_qrconnect/"
	hongguoQROrigin          = "https://hongguoduanju.com"
	hongguoQRUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"
	hongguoAccountInfoPath   = "/passport/account/info/v2/"
	hongguoUserInfoPath      = "/reading/user/info/v1/"
	hongguoHistoryPath       = "/reading/bookapi/read_history/list/v"
	hongguoHistoryUpdatePath = "/reading/bookapi/read_history/update/v"
	hongguoProgressPath      = "/reading/bookapi/read_progress/upload/v"
	hongguoFavoriteListPath  = "/reading/bookapi/bookshelf/video/list/v"
	hongguoFavoritePath      = "/reading/bookapi/bookshelf/video/update/v"
	hongguoLikePath          = "/novel/articleapi/do_action/v1/"
	hongguoLikeListPath      = "/reading/ugc/action/mget/v"
	hongguoReserveListPath   = "/reading/user/subscribe/list/v1/"
	hongguoReservePath       = "/reading/user/subscribe/delete/v"
	hongguoReserveAddPath    = "/reading/bookapi/search/uncover_subscribe/v1/"
	hongguoPersonalPath      = "/reading/bookapi/bookmall/tab/v"
	hongguoBookmallCellPath  = "/reading/bookapi/bookmall/cell/change/v"
)

var hongguoMobilePattern = regexp.MustCompile(`^1\d{10}$`)
var hongguoCodePattern = regexp.MustCompile(`^\d{4,6}$`)

var hongguoCookieNames = map[string]bool{
	"sessionid": true, "sessionid_ss": true, "sid_tt": true, "sid_guard": true,
	"uid_tt": true, "uid_tt_ss": true, "odin_tt": true, "passport_csrf_token": true,
	"passport_csrf_token_default": true, "store-region": true, "store-region-src": true,
	"install_id": true, "ttreq": true, "multi_sids": true, "n_mh": true, "d_ticket": true,
	"ttwid": true,
}

type hongguoAccount struct {
	Version   int               `json:"version"`
	Mobile    string            `json:"mobile,omitempty"`
	UID       string            `json:"uid,omitempty"`
	Name      string            `json:"name,omitempty"`
	Avatar    string            `json:"avatar,omitempty"`
	Cookies   map[string]string `json:"cookies,omitempty"`
	UpdatedAt time.Time         `json:"updatedAt,omitempty"`
}

func (account hongguoAccount) loggedIn() bool {
	return account.Cookies["sessionid"] != "" || account.Cookies["sid_tt"] != ""
}

func (account hongguoAccount) clone() hongguoAccount {
	next := account
	next.Cookies = make(map[string]string, len(account.Cookies))
	for name, value := range account.Cookies {
		next.Cookies[name] = value
	}
	return next
}

func (account *hongguoAccount) sanitize() {
	if account.Cookies == nil {
		account.Cookies = map[string]string{}
	}
	account.Version = 1
	account.Mobile = maskHongguoMobile(account.Mobile)
	account.Name = truncate(strings.TrimSpace(account.Name), 64)
	account.UID = truncate(strings.TrimSpace(account.UID), 32)
	account.Avatar = truncate(strings.TrimSpace(account.Avatar), 512)
	kept := map[string]string{}
	for name, value := range account.Cookies {
		if hongguoCookieNames[name] && hongguoCookieValue(value) {
			kept[name] = value
		}
	}
	account.Cookies = kept
}

func (account hongguoAccount) public() map[string]any {
	return map[string]any{
		"loggedIn": account.loggedIn(),
		"name":     account.Name,
		"mobile":   account.Mobile,
		"uid":      account.UID,
		"avatar":   account.Avatar,
	}
}

func maskHongguoMobile(value string) string {
	digits := strings.TrimSpace(value)
	if !hongguoMobilePattern.MatchString(digits) {
		return ""
	}
	return digits[:3] + "****" + digits[len(digits)-4:]
}

func hongguoCookieValue(value string) bool {
	if value == "" || len(value) > 2048 || strings.ContainsAny(value, "\r\n; ") {
		return false
	}
	for _, r := range value {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

func hongguoMixMobile(mobile string) (string, error) {
	mobile = strings.TrimSpace(mobile)
	if !hongguoMobilePattern.MatchString(mobile) {
		return "", errors.New("请输入 11 位手机号")
	}
	raw := make([]byte, len(mobile))
	for i := 0; i < len(mobile); i++ {
		raw[i] = mobile[i] ^ 0x05
	}
	return hex.EncodeToString(raw), nil
}

func (engine *nativeEngine) loadHongguoAccount() {
	data, err := os.ReadFile(filepath.Join(engine.directory, hongguoAccountFile))
	if err != nil {
		return
	}
	var account hongguoAccount
	if json.Unmarshal(data, &account) != nil || account.Version != 1 {
		return
	}
	account.sanitize()
	client := engine.downloader.hongguoClient()
	client.mu.Lock()
	client.account = account
	client.mu.Unlock()
}

func (engine *nativeEngine) saveHongguoAccount(account hongguoAccount) error {
	account.sanitize()
	account.UpdatedAt = time.Now()
	client := engine.downloader.hongguoClient()
	client.mu.Lock()
	client.account = account
	client.mu.Unlock()
	path := filepath.Join(engine.directory, hongguoAccountFile)
	if !account.loggedIn() {
		err := os.Remove(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	body, err := json.Marshal(account)
	if err != nil {
		return err
	}
	return writeNativeCacheFile(path, body)
}

func (downloader *Downloader) hongguoAccountSnapshot() hongguoAccount {
	client := downloader.hongguoClient()
	client.mu.Lock()
	defer client.mu.Unlock()
	return client.account.clone()
}

func (downloader *Downloader) hongguoSessionCookies() (string, string, []string) {
	account := downloader.hongguoAccountSnapshot()
	csrf := account.Cookies["passport_csrf_token"]
	csrfDefault := account.Cookies["passport_csrf_token_default"]
	if csrfDefault == "" {
		csrfDefault = csrf
	}
	var extra []string
	for _, name := range []string{"sessionid", "sessionid_ss", "sid_tt", "sid_guard", "uid_tt", "uid_tt_ss", "odin_tt", "ttwid", "multi_sids", "n_mh", "d_ticket"} {
		if value := account.Cookies[name]; value != "" {
			extra = append(extra, name+"="+value)
		}
	}
	return csrf, csrfDefault, extra
}

func (engine *nativeEngine) hongguoAccountAction(ctx context.Context, input nativeInput) (any, error) {
	switch input.Action {
	case "hongguoAccount":
		return engine.downloader.hongguoAccountSnapshot().public(), nil
	case "hongguoSendCode":
		return map[string]any{"sent": true}, engine.hongguoSendCode(ctx, input.Query)
	case "hongguoSmsLogin":
		return engine.hongguoSmsLogin(ctx, input.Query, input.Command)
	case "hongguoQrStart":
		return engine.hongguoQRStart(ctx)
	case "hongguoQrPoll":
		return engine.hongguoQRPoll(ctx, input.Query)
	case "hongguoLogout":
		if err := engine.saveHongguoAccount(hongguoAccount{}); err != nil {
			return nil, err
		}
		return engine.downloader.hongguoAccountSnapshot().public(), nil
	case "hongguoHistory":
		return engine.hongguoLibrary(ctx, "history", input.Page)
	case "hongguoFavorites":
		return engine.hongguoLibrary(ctx, "favorites", input.Page)
	case "hongguoLikes":
		return engine.hongguoLibrary(ctx, "likes", input.Page)
	case "hongguoReservations":
		return engine.hongguoLibrary(ctx, "reservations", input.Page)
	case "hongguoPersonal":
		return engine.hongguoLibrary(ctx, "personal", input.Page)
	case "hongguoFavorite":
		return engine.hongguoShelf(ctx, input.Drama, input.Command == "add")
	case "hongguoLike":
		return engine.hongguoLike(ctx, input.Drama, input.Command == "add")
	case "hongguoReservation":
		return engine.hongguoReservation(ctx, input.Drama, input.Command)
	case "hongguoProgress":
		return engine.hongguoProgress(ctx, input)
	case "hongguoHistorySync":
		return engine.hongguoCloudWatches(ctx)
	default:
		return nil, errors.New("不支持的应用操作")
	}
}

func (engine *nativeEngine) requireHongguoAccount() (hongguoAccount, error) {
	account := engine.downloader.hongguoAccountSnapshot()
	if !account.loggedIn() {
		return hongguoAccount{}, errors.New("请先登录红果账号")
	}
	return account, nil
}

func (engine *nativeEngine) hongguoSendCode(ctx context.Context, mobile string) error {
	mixed, err := hongguoMixMobile(mobile)
	if err != nil {
		return err
	}
	form := url.Values{
		"mix_mode": {"1"}, "mobile": {mixed}, "type": {"24"}, "auto_read": {"0"},
		"account_sdk_source": {"app"}, "passport_support_flow": {"captcha,verify"}, "unbind_exist": {"34"},
	}
	result, header, err := engine.downloader.hongguoAccountCall(ctx, http.MethodPost, hongguoSendCodePath, nil, form, nil)
	if err != nil {
		return err
	}
	if err := hongguoPassportError(result); err != nil {
		return err
	}
	account := engine.downloader.hongguoAccountSnapshot()
	account.absorb(header, result)
	return engine.saveHongguoAccount(account)
}

func (engine *nativeEngine) hongguoSmsLogin(ctx context.Context, mobile, code string) (map[string]any, error) {
	mixed, err := hongguoMixMobile(mobile)
	if err != nil {
		return nil, err
	}
	code = strings.TrimSpace(code)
	if !hongguoCodePattern.MatchString(code) {
		return nil, errors.New("请输入短信验证码")
	}
	form := url.Values{
		"mix_mode": {"1"}, "mobile": {mixed}, "code": {code},
		"account_sdk_source": {"app"}, "passport_support_flow": {"captcha,verify"},
	}
	result, header, err := engine.downloader.hongguoAccountCall(ctx, http.MethodPost, hongguoSmsLoginPath, nil, form, nil)
	if err != nil {
		return nil, err
	}
	if err := hongguoPassportError(result); err != nil {
		return nil, err
	}
	account := engine.downloader.hongguoAccountSnapshot()
	account.Mobile = maskHongguoMobile(mobile)
	account.absorb(header, result)
	if !account.loggedIn() {
		return nil, errors.New("登录未完成，没有拿到会话")
	}
	engine.hongguoFillProfile(ctx, &account)
	if err := engine.saveHongguoAccount(account); err != nil {
		return nil, err
	}
	return account.public(), nil
}

func (engine *nativeEngine) hongguoQRStart(ctx context.Context) (map[string]any, error) {
	result, header, err := engine.downloader.hongguoWebQRCall(ctx, hongguoQRPath, hongguoQRQuery(""))
	if err != nil {
		return nil, err
	}
	if err := hongguoPassportError(result); err != nil {
		return nil, err
	}
	data := nestedMap(result, "data")
	if data == nil {
		data = result
	}
	token := firstNonEmpty(mapString(data, "token", "qrcode_token"), mapString(result, "token"))
	if token == "" || len(token) > 512 {
		return nil, errors.New("扫码登录没有返回二维码")
	}
	image, link := hongguoQRImage(firstNonEmpty(mapString(data, "qrcode", "qrcode_url", "qrcode_index_url"), mapString(result, "qrcode")))
	account := engine.downloader.hongguoAccountSnapshot()
	account.absorb(header, result)
	if err := engine.saveHongguoAccount(account); err != nil {
		return nil, err
	}
	client := engine.downloader.hongguoClient()
	client.mu.Lock()
	client.qrToken = token
	client.mu.Unlock()
	return map[string]any{"status": "waiting", "token": token, "image": image, "url": link}, nil
}

func (engine *nativeEngine) hongguoQRPoll(ctx context.Context, token string) (map[string]any, error) {
	token = strings.TrimSpace(token)
	client := engine.downloader.hongguoClient()
	client.mu.Lock()
	if token == "" {
		token = client.qrToken
	}
	client.mu.Unlock()
	if token == "" || len(token) > 512 {
		return nil, errors.New("扫码登录未完成，请重试")
	}
	result, header, err := engine.downloader.hongguoWebQRCall(ctx, hongguoQRPollPath, hongguoQRQuery(token))
	if err != nil {
		return nil, err
	}
	account := engine.downloader.hongguoAccountSnapshot()
	account.absorb(header, result)
	status := hongguoQRStatus(result)
	if status == "confirmed" || account.loggedIn() && status != "expired" {
		if !account.loggedIn() {
			return map[string]any{"status": "scanned", "token": token}, nil
		}
		engine.hongguoFillProfile(ctx, &account)
		if err := engine.saveHongguoAccount(account); err != nil {
			return nil, err
		}
		public := account.public()
		public["status"] = "confirmed"
		public["token"] = token
		return public, nil
	}
	if status == "expired" {
		return map[string]any{"status": "expired", "token": token}, nil
	}
	if err := hongguoPassportError(result); err != nil && status == "waiting" {
		return nil, err
	}
	return map[string]any{"status": status, "token": token}, nil
}

func (engine *nativeEngine) hongguoFillProfile(ctx context.Context, account *hongguoAccount) {
	client := engine.downloader.hongguoClient()
	client.mu.Lock()
	client.account = account.clone()
	client.mu.Unlock()
	for _, path := range []string{hongguoUserInfoPath, hongguoAccountInfoPath} {
		result, header, err := engine.downloader.hongguoAccountCall(ctx, http.MethodGet, path, nil, nil, nil)
		if err != nil {
			continue
		}
		account.absorb(header, result)
		data := nestedMap(result, "data")
		if data == nil {
			data = result
		}
		user := nestedMap(data, "user", "user_info")
		if user == nil {
			user = data
		}
		account.Name = firstNonEmpty(account.Name, mapString(user, "nickname", "screen_name", "name", "user_name"))
		for _, candidate := range []string{
			mapString(user, "user_id_str", "user_id"),
			mapString(user, "uid"),
			mapString(user, "id"),
		} {
			if hongguoNumericID.MatchString(candidate) && candidate != "0" {
				account.UID = candidate
				break
			}
		}
		if account.UID == "" {
			account.UID = firstNonEmpty(mapString(user, "uid", "user_id", "id"))
		}
		account.Avatar = firstNonEmpty(account.Avatar, mapString(user, "avatar", "avatar_url", "avatar_uri"))
	}
	account.sanitize()
}

func (engine *nativeEngine) hongguoLibrary(ctx context.Context, kind string, page int) (map[string]any, error) {
	if _, err := engine.requireHongguoAccount(); err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	if page > 50 {
		page = 50
	}
	method := http.MethodGet
	var path string
	var query url.Values
	pageSize := 20
	switch kind {
	case "history":
		path = hongguoHistoryPath
		pageSize = 0
		offset := (page - 1) * 20
		firstLoad := "false"
		if offset == 0 {
			firstLoad = "true"
		}
		query = url.Values{
			"limit":                      {"0"},
			"query_soft_deleted":         {"false"},
			"last_min_read_timestamp_ms": {"0"},
			"full_field":                 {"false"},
			"book_type":                  {"2"},
			"offset":                     {strconv.Itoa(offset)},
			"is_first_load":              {firstLoad},
		}
	case "favorites":
		path = hongguoFavoriteListPath
		pageSize = 0
		if page > 1 {
			return map[string]any{"items": []nativeDrama{}, "hasMore": false, "page": page, "warning": ""}, nil
		}
		userID, err := engine.hongguoTargetUserID(ctx)
		if err != nil {
			return nil, err
		}
		query = url.Values{"target_user_id": {userID}}
	case "likes":
		path = hongguoLikeListPath
		pageSize = 100
		offset := (page - 1) * pageSize
		query = url.Values{
			"object_type_list": {"6,15,10"},
			"action_type":      {"3"},
			"offset":           {strconv.Itoa(offset)},
			"count":            {strconv.Itoa(pageSize)},
		}
	case "reservations":
		return engine.hongguoReservationPage(ctx, page)
	case "personal":
		path = hongguoPersonalPath
		offset := (page - 1) * pageSize
		query = url.Values{
			"need_personal_recommend": {"1"},
			"offset":                  {strconv.Itoa(offset)},
		}
	default:
		return nil, errors.New("不支持的应用操作")
	}
	result, _, err := engine.downloader.hongguoAccountCall(ctx, method, path, query, nil, nil)
	if err != nil {
		return nil, err
	}
	if err := hongguoReadingError(result); err != nil {
		return nil, err
	}
	items := hongguoCollectDramas(result, 100)
	warning := ""
	if kind == "favorites" {
		hydrated, err := engine.hongguoShelfDramas(ctx, result, items)
		if err != nil {
			return nil, err
		}
		if ids := hongguoShelfSeriesIDs(result); len(ids) > 0 {
			items = hydrated
			if len(items) == 0 {
				warning = "收藏已读到，剧目信息暂时取不到"
			}
		}
	}
	if kind == "personal" && len(items) == 0 && warning == "" {
		warning = "暂时没有可推荐的剧"
	}
	more := pageSize > 0 && len(items) >= pageSize
	if explicit, ok := hongguoExplicitMore(result); ok {
		more = explicit
	}
	return map[string]any{"items": items, "hasMore": more, "page": page, "warning": warning}, nil
}

func (engine *nativeEngine) hongguoShelf(ctx context.Context, drama nativeDrama, add bool) (map[string]any, error) {
	if _, err := engine.requireHongguoAccount(); err != nil {
		return nil, err
	}
	seriesID, err := hongguoSeriesID(drama)
	if err != nil {
		return nil, err
	}
	operate := 1
	if add {
		operate = 0
	}
	payload := map[string]any{
		"is_cancelled": false,
		"shark_extra": map[string]any{
			"enter_from":         "MainFragmentActivity",
			"inactive_type":      "0",
			"is_active_behavior": "true",
			"page_list":          "MainFragmentActivity",
			"previous_page":      "",
		},
		"update_bookshelf_video_list": []any{map[string]any{
			"book_id":                  seriesID,
			"book_type":                2,
			"modify_time":              time.Now().UnixMilli(),
			"video_shelf_operate_type": operate,
		}},
	}
	result, _, err := engine.downloader.hongguoAccountCall(ctx, http.MethodPost, hongguoFavoritePath, nil, nil, payload)
	if err != nil {
		return nil, err
	}
	if err := hongguoReadingError(result); err != nil {
		return nil, err
	}
	return map[string]any{"done": true}, nil
}

func hongguoLikePayload(seriesID, videoID string, add bool) map[string]any {
	action := 4
	if add {
		action = 3
	}
	return map[string]any{
		"action_category":      1,
		"action_reason_remark": "like_click",
		"action_type":          action,
		"object_id":            videoID,
		"object_type":          6,
		"video_id":             seriesID,
		"shark_param": map[string]any{
			"enter_from":    "MainFragmentActivity",
			"previous_page": "",
			"page_list":     "MainFragmentActivity",
		},
		"business_param": map[string]any{
			"book_id":          0,
			"has_aigc_content": false,
			"modify_count":     0,
		},
	}
}

func (engine *nativeEngine) hongguoLike(ctx context.Context, drama nativeDrama, add bool) (map[string]any, error) {
	if _, err := engine.requireHongguoAccount(); err != nil {
		return nil, err
	}
	seriesID, err := hongguoSeriesID(drama)
	if err != nil {
		return nil, err
	}
	videoID := strings.TrimSpace(drama.SourceVideoID)
	if !hongguoNumericID.MatchString(videoID) {
		videoID, err = engine.downloader.hongguoFirstEpisodeVideoID(ctx, seriesID)
		if err != nil {
			return nil, err
		}
	}
	result, _, err := engine.downloader.hongguoAccountCall(ctx, http.MethodPost, hongguoLikePath, nil, nil, hongguoLikePayload(seriesID, videoID, add))
	if err != nil {
		return nil, err
	}
	if err := hongguoReadingError(result); err != nil {
		if add && hongguoLikeDuplicate(result) {
			return map[string]any{"done": true}, nil
		}
		return nil, err
	}
	return map[string]any{"done": true}, nil
}

func hongguoLikeDuplicate(result map[string]any) bool {
	message := firstNonEmpty(mapString(result, "message", "msg"), mapString(nestedMap(result, "data"), "message", "msg"))
	return strings.Contains(message, "重复操作")
}

func (engine *nativeEngine) hongguoReservation(ctx context.Context, drama nativeDrama, command string) (map[string]any, error) {
	if _, err := engine.requireHongguoAccount(); err != nil {
		return nil, err
	}
	seriesID, err := hongguoSeriesID(drama)
	if err != nil {
		return nil, err
	}
	path := hongguoReservePath
	payload := map[string]any{"book_id": seriesID, "series_id": seriesID, "book_type": 2, "op_type": 2, "tab_type": 13, "req_ids": []string{seriesID}}
	if command != "remove" {
		id, parseErr := strconv.ParseInt(seriesID, 10, 64)
		if parseErr != nil || id < 1 {
			return nil, errors.New("预约编号无效")
		}
		path = hongguoReserveAddPath
		payload = map[string]any{"item_id": id, "item_type": 3, "op_type": 1, "subscribe_source": 0}
	}
	result, _, err := engine.downloader.hongguoAccountCall(ctx, http.MethodPost, path, nil, nil, payload)
	if err != nil {
		return nil, err
	}
	if err := hongguoReadingError(result); err != nil {
		return nil, err
	}
	return map[string]any{"done": true}, nil
}

func (engine *nativeEngine) hongguoProgress(ctx context.Context, input nativeInput) (map[string]any, error) {
	account := engine.downloader.hongguoAccountSnapshot()
	if !account.loggedIn() {
		return map[string]any{"skipped": true}, nil
	}
	seriesID, err := hongguoSeriesID(input.Drama)
	if err != nil {
		return map[string]any{"skipped": true}, nil
	}
	bookID, err := strconv.ParseInt(seriesID, 10, 64)
	if err != nil || bookID < 1 {
		return map[string]any{"skipped": true}, nil
	}
	millis := input.StartMS
	if millis < 0 {
		millis = 0
	}
	duration := input.DurationMS
	if duration < 0 {
		duration = 0
	}
	index := input.Index
	if index < 1 {
		index = 1
	}
	when := input.UpdatedAt
	if when < 1 {
		when = time.Now().UnixMilli()
	}
	item := map[string]any{
		"book_id": bookID, "book_type": 2, "vid_index": index, "chapter_index": 0,
		"is_delete": false, "current_play_position": millis, "duration": duration,
		"player_accumulate_total_time": millis,
		"read_timestamp_ms":            when, "update_timestamp_ms": when,
	}
	if vid := hongguoVideoID(input.VideoID); vid > 0 {
		item["vid"] = vid
	}
	result, _, err := engine.downloader.hongguoAccountCall(ctx, http.MethodPost, hongguoHistoryUpdatePath, nil, nil, map[string]any{
		"update_datas": []any{item},
	})
	if err != nil {
		return nil, err
	}
	if err := hongguoReadingError(result); err != nil {
		return nil, err
	}
	progress := map[string]any{
		"book_id": bookID, "book_type": 2, "vid_index": index,
		"current_play_time": millis, "read_timestamp_ms": when,
	}
	if vid, ok := item["vid"]; ok {
		progress["item_id"] = vid
	}
	progressResult, _, progressErr := engine.downloader.hongguoAccountCall(ctx, http.MethodPost, hongguoProgressPath, nil, nil, map[string]any{
		"books": []any{progress},
	})
	if progressErr == nil {
		_ = hongguoReadingError(progressResult)
	}
	return map[string]any{"done": true}, nil
}

func hongguoVideoID(value string) int64 {
	value = strings.TrimSpace(value)
	if cut := strings.LastIndex(value, ":"); cut >= 0 {
		value = value[cut+1:]
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return id
}

func (engine *nativeEngine) hongguoCloudWatches(ctx context.Context) (map[string]any, error) {
	account := engine.downloader.hongguoAccountSnapshot()
	if !account.loggedIn() {
		return map[string]any{"items": []any{}, "loggedIn": false}, nil
	}
	offset := 0
	var rows []any
	for page := 0; page < 5; page++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		firstLoad := "false"
		if offset == 0 {
			firstLoad = "true"
		}
		result, _, err := engine.downloader.hongguoAccountCall(ctx, http.MethodGet, hongguoHistoryPath, url.Values{
			"limit": {"0"}, "query_soft_deleted": {"false"}, "last_min_read_timestamp_ms": {"0"},
			"full_field": {"false"}, "book_type": {"2"}, "offset": {strconv.Itoa(offset)},
			"is_first_load": {firstLoad},
		}, nil, nil)
		if err != nil {
			return nil, err
		}
		if err := hongguoReadingError(result); err != nil {
			return nil, err
		}
		data := nestedMap(result, "data")
		if data == nil {
			data = result
		}
		rows = append(rows, anyList(data["data_list"])...)
		more, known := hongguoExplicitMore(result)
		next := int(hongguoMapFloat(data, "next_offset"))
		if !known || !more || next <= offset {
			break
		}
		offset = next
	}
	type cloudWatch struct {
		drama    nativeDrama
		episode  int
		position float64
		duration float64
		updated  int64
	}
	var watches []cloudWatch
	seen := map[string]bool{}
	for _, row := range rows {
		entry, _ := row.(map[string]any)
		if entry == nil || entry["is_delete"] == true {
			continue
		}
		bookType := mapString(entry, "book_type")
		if bookType != "" && bookType != "2" {
			continue
		}
		drama := hongguoAccountDrama(entry)
		if drama.ID == "" || drama.Title == "" || drama.Title == drama.SourceID || seen[drama.ID] {
			continue
		}
		updated := int64(hongguoMapFloat(entry, "read_timestamp_ms"))
		if updated < 1 {
			continue
		}
		episode := int(hongguoMapFloat(entry, "vid_index"))
		if episode < 1 {
			episode = 1
		}
		position := hongguoMapFloat(entry, "current_play_position") / 1000
		duration := hongguoMapFloat(entry, "duration") / 1000
		if position < 0 {
			position = 0
		}
		if duration < 0 {
			duration = 0
		}
		seen[drama.ID] = true
		watches = append(watches, cloudWatch{drama: drama, episode: episode, position: position, duration: duration, updated: updated})
	}
	sort.Slice(watches, func(i, j int) bool { return watches[i].updated > watches[j].updated })
	if len(watches) > 500 {
		watches = watches[:500]
	}
	items := make([]map[string]any, 0, len(watches))
	for _, watch := range watches {
		items = append(items, map[string]any{
			"drama": watch.drama, "episode": watch.episode,
			"position": watch.position, "duration": watch.duration, "updatedAt": watch.updated,
		})
	}
	return map[string]any{"items": items, "loggedIn": true}, nil
}

func hongguoMapFloat(node map[string]any, key string) float64 {
	if node == nil {
		return 0
	}
	switch typed := node[key].(type) {
	case json.Number:
		value, _ := typed.Float64()
		return value
	case float64:
		return typed
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case string:
		value, _ := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return value
	default:
		return 0
	}
}

func (engine *nativeEngine) hongguoReservationPage(ctx context.Context, page int) (map[string]any, error) {
	offset := (page - 1) * 20
	text := strconv.Itoa(offset)
	var items []nativeDrama
	seen := map[string]bool{}
	more := false
	var firstErr error
	loaded := 0
	for _, online := range []string{"true", "false"} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		query := url.Values{
			"tab_type":             {"13"},
			"subscribe_order_type": {"0"},
			"swipe_type":           {"0"},
			"need_calendar_schema": {"false"},
			"offset":               {text},
			"limit":                {"20"},
			"is_online":            {online},
			"subscribe_offset":     {text},
		}
		result, _, err := engine.downloader.hongguoAccountCall(ctx, http.MethodGet, hongguoReserveListPath, query, nil, nil)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := hongguoReadingError(result); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		loaded++
		if explicit, ok := hongguoExplicitMore(result); ok && explicit {
			more = true
		}
		for _, drama := range hongguoReservationDramas(result) {
			if drama.ID == "" || seen[drama.ID] {
				continue
			}
			seen[drama.ID] = true
			items = append(items, drama)
		}
	}
	if loaded == 0 {
		if firstErr == nil {
			firstErr = errors.New("红果接口没有返回数据")
		}
		return nil, firstErr
	}
	return map[string]any{"items": items, "hasMore": more, "page": page, "warning": ""}, nil
}

func hongguoReservationDramas(result map[string]any) []nativeDrama {
	var rows []any
	if data := nestedMap(result, "data"); data != nil {
		rows = append(rows, anyList(data["subscribe_items"])...)
	}
	rows = append(rows, anyList(result["subscribe_items"])...)
	items := make([]nativeDrama, 0, len(rows))
	for _, row := range rows {
		item, _ := row.(map[string]any)
		drama, ok := hongguoReservationDrama(item)
		if ok {
			items = append(items, drama)
		}
	}
	return items
}

func hongguoReservationDrama(item map[string]any) (nativeDrama, bool) {
	drama, ok := hongguoReservationEntryDrama(item)
	if !ok {
		return nativeDrama{}, false
	}
	online := mapString(item, "is_online") != "false"
	if online {
		if strings.TrimSpace(drama.ReleaseStatus) == "" || drama.ReleaseStatus == "unknown" {
			drama.ReleaseStatus = "released"
		}
	} else {
		drama.ReleaseStatus = "upcoming"
		if text := strings.TrimSpace(mapString(item, "expected_rec_text")); text != "" {
			drama.OnlineDate = text
		}
	}
	return drama, true
}

func hongguoReservationEntryDrama(item map[string]any) (nativeDrama, bool) {
	if item == nil {
		return nativeDrama{}, false
	}
	nested, _ := item["subscribe_data"].(map[string]any)
	if nested != nil {
		if drama := hongguoDramaFromAny(nested, hongguoReservationCategory(item)); drama.ID != "" {
			if usable, ok := hongguoUsableDrama(drama); ok {
				return usable, true
			}
		}
	}
	id := firstNonEmpty(mapString(item, "series_id_str", "series_id", "book_id", "item_id"), mapString(nested, "series_id_str", "series_id", "item_id"))
	title := firstNonEmpty(mapString(item, "name", "title", "series_title", "series_name"), mapString(nested, "title", "series_title", "series_name", "name"))
	if !hongguoNumericID.MatchString(id) || title == "" || title == id {
		return nativeDrama{}, false
	}
	shaped := map[string]any{
		"series_id_str": id,
		"title":         title,
		"cover":         firstNonEmpty(mapString(item, "cover", "cover_url", "series_cover"), mapString(nested, "cover", "series_cover", "horiz_cover")),
		"series_intro":  firstNonEmpty(mapString(item, "item_desc"), mapString(nested, "video_desc", "series_intro")),
		"episode_cnt":   firstNonEmpty(mapString(nested, "episode_cnt"), mapString(item, "episode_cnt")),
		"category_name": hongguoReservationCategory(item),
	}
	return hongguoUsableDrama(hongguoDramaFromAny(shaped, ""))
}

func hongguoReservationCategory(item map[string]any) string {
	label := mapString(item, "category")
	if mapString(item, "is_online") == "false" {
		if label == "" {
			return "待上线"
		}
		return "待上线 · " + label
	}
	return label
}

func (engine *nativeEngine) hongguoTargetUserID(ctx context.Context) (string, error) {
	account, err := engine.requireHongguoAccount()
	if err != nil {
		return "", err
	}
	if hongguoNumericID.MatchString(account.UID) && account.UID != "0" {
		return account.UID, nil
	}
	engine.hongguoFillProfile(ctx, &account)
	if err := engine.saveHongguoAccount(account); err != nil {
		return "", err
	}
	if !hongguoNumericID.MatchString(account.UID) || account.UID == "0" {
		return "", errors.New("红果账号没有用户编号，请重新登录")
	}
	return account.UID, nil
}

func hongguoSeriesID(drama nativeDrama) (string, error) {
	_, id, ok := splitProviderDramaID(drama.ID)
	if !ok || !hongguoNumericID.MatchString(id) {
		id = strings.TrimSpace(drama.SourceID)
	}
	if !hongguoNumericID.MatchString(id) {
		return "", errors.New("剧 id 不合法")
	}
	return id, nil
}

func (account *hongguoAccount) absorb(header http.Header, body map[string]any) {
	if account.Cookies == nil {
		account.Cookies = map[string]string{}
	}
	for _, line := range header.Values("Set-Cookie") {
		pair := strings.SplitN(strings.TrimSpace(strings.Split(line, ";")[0]), "=", 2)
		if len(pair) != 2 || !hongguoCookieNames[pair[0]] {
			continue
		}
		if pair[1] == "" || strings.EqualFold(pair[1], "deleted") {
			delete(account.Cookies, pair[0])
			continue
		}
		if hongguoCookieValue(pair[1]) {
			account.Cookies[pair[0]] = pair[1]
		}
	}
	hongguoAbsorbCookieMap(account.Cookies, body)
	if data := nestedMap(body, "data"); data != nil {
		hongguoAbsorbCookieMap(account.Cookies, data)
		if session := mapString(data, "session_key"); session != "" && hongguoCookieValue(session) && account.Cookies["sessionid"] == "" {
			account.Cookies["sessionid"] = session
		}
	}
	account.sanitize()
}

func hongguoAbsorbCookieMap(into map[string]string, body map[string]any) {
	for name, value := range body {
		text := mapString(map[string]any{name: value}, name)
		if hongguoCookieNames[name] && hongguoCookieValue(text) {
			into[name] = text
		}
	}
}

func hongguoPassportError(result map[string]any) error {
	if result == nil {
		return errors.New("红果账号接口没有返回数据")
	}
	data := nestedMap(result, "data")
	message := firstNonEmpty(mapString(data, "description", "message"), mapString(result, "message", "description"))
	code := firstNonEmpty(mapString(data, "error_code"), mapString(result, "error_code"))
	combined := strings.ToLower(message + " " + code)
	if strings.Contains(combined, "captcha") || strings.Contains(message, "人机") || strings.Contains(message, "验证码验证") || code == "1105" || code == "1104" {
		return errors.New("需要人机验证，请改用扫码登录")
	}
	if mapString(data, "sms_code_key") != "" || mapString(result, "passport_mfa_retry_tag") != "" {
		return errors.New("需要人机验证，请改用扫码登录")
	}
	if message == "success" || strings.EqualFold(message, "ok") || code == "0" || code == "" && (data != nil || mapString(result, "message") == "") {
		if code == "" && message != "" && message != "success" && !strings.EqualFold(message, "ok") {
			return errors.New(truncate(message, 80))
		}
		return nil
	}
	if message != "" {
		return errors.New(truncate(message, 80))
	}
	return errors.New("红果账号接口没有返回成功")
}

func hongguoReadingError(result map[string]any) error {
	if result == nil {
		return errors.New("红果接口没有返回数据")
	}
	code := firstNonEmpty(mapString(result, "code", "status_code"), mapString(nestedMap(result, "BaseResp"), "StatusCode"))
	if code != "" && code != "0" {
		message := firstNonEmpty(mapString(result, "message", "msg"), code)
		return errors.New(truncate("红果接口暂不可用（"+message+"）", 80))
	}
	return nil
}

func hongguoQRStatus(result map[string]any) string {
	data := nestedMap(result, "data")
	status := strings.ToLower(firstNonEmpty(mapString(data, "status", "qr_status"), mapString(result, "status")))
	switch status {
	case "confirmed", "success", "authorized":
		return "confirmed"
	case "scanned", "scaned":
		return "scanned"
	case "expired", "refused", "canceled", "cancelled":
		return "expired"
	default:
		return "waiting"
	}
}

func hongguoQRImage(value string) (string, string) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return "", value
	}
	if comma := strings.Index(value, ","); strings.HasPrefix(value, "data:image") && comma >= 0 {
		value = value[comma+1:]
	}
	if len(value) > 2_000_000 {
		return "", ""
	}
	return value, ""
}

func hongguoExplicitMore(result map[string]any) (bool, bool) {
	nodes := []map[string]any{result, nestedMap(result, "data")}
	for _, node := range nodes {
		if node == nil {
			continue
		}
		for _, key := range []string{"has_more", "hasMore"} {
			value, ok := node[key]
			if !ok {
				continue
			}
			switch typed := value.(type) {
			case bool:
				return typed, true
			case string:
				return typed == "1" || typed == "true", true
			case float64:
				return typed != 0, true
			}
		}
	}
	return false, false
}

func hongguoCollectDramas(root map[string]any, limit int) []nativeDrama {
	if limit < 1 {
		limit = 100
	}
	var items []nativeDrama
	seen := map[string]bool{}
	var walk func(any, int)
	walk = func(value any, depth int) {
		if depth > 8 || len(items) >= limit {
			return
		}
		switch typed := value.(type) {
		case []any:
			for _, entry := range typed {
				walk(entry, depth+1)
			}
		case map[string]any:
			if drama := hongguoAccountDrama(typed); drama.ID != "" && !seen[drama.ID] {
				seen[drama.ID] = true
				items = append(items, drama)
			}
			for _, key := range []string{
				"data", "list", "book_list", "video_list", "cell_list", "tab_item", "cells",
				"book_data", "book_info", "series_info", "cell_data", "data_list",
				"subscribe_items", "subscribe_item", "subscribe_data", "user_action",
				"mixed_data_list", "video_data", "video_shelf_info",
			} {
				if child, ok := typed[key]; ok {
					walk(child, depth+1)
				}
			}
		}
	}
	walk(root, 0)
	return items
}

func hongguoAccountDrama(value map[string]any) nativeDrama {
	if drama := hongguoDramaFromAny(value, ""); drama.ID != "" {
		if usable, ok := hongguoUsableDrama(drama); ok {
			return usable
		}
	}
	id := firstNonEmpty(mapString(value, "series_id_str", "series_id", "book_id_str", "book_id", "video_series_id", "group_id"))
	title := firstNonEmpty(mapString(value, "title", "book_name", "series_name", "series_title", "name"))
	if !hongguoNumericID.MatchString(id) || title == "" || title == id {
		return nativeDrama{}
	}
	shaped := map[string]any{
		"series_id_str": id,
		"title":         title,
		"cover":         firstNonEmpty(mapString(value, "cover", "thumb_url", "image_url", "book_cover", "series_cover", "series_cover_url")),
		"series_intro":  firstNonEmpty(mapString(value, "abstract", "intro", "desc", "description")),
		"episode_cnt":   mapString(value, "episode_cnt", "serial_count"),
	}
	return nativeNormalize(hongguoDramaFromAny(shaped, ""))
}

func hongguoUsableDrama(drama Drama) (nativeDrama, bool) {
	raw := strings.TrimSpace(firstNonEmpty(drama.Title, drama.Name))
	sourceID := strings.TrimSpace(drama.SourceID)
	if sourceID == "" {
		_, sourceID, _ = splitProviderDramaID(drama.ID)
	}
	if raw == "" || raw == sourceID {
		return nativeDrama{}, false
	}
	normalized := nativeNormalize(drama)
	if normalized.ID == "" || normalized.Title == "" || normalized.Title == normalized.SourceID {
		return nativeDrama{}, false
	}
	return normalized, true
}

func hongguoShelfSeriesIDs(result map[string]any) []string {
	var ids []string
	seen := map[string]bool{}
	collect := func(node map[string]any) {
		if node == nil {
			return
		}
		for _, row := range anyList(node["video_shelf_info"]) {
			item, _ := row.(map[string]any)
			id := mapString(item, "series_id_str", "series_id", "book_id")
			bookType := mapString(item, "book_type")
			if !hongguoNumericID.MatchString(id) || id == "0" || seen[id] || bookType == "0" {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	collect(nestedMap(result, "data"))
	collect(result)
	return ids
}

func (engine *nativeEngine) hongguoShelfDramas(ctx context.Context, result map[string]any, parsed []nativeDrama) ([]nativeDrama, error) {
	ids := hongguoShelfSeriesIDs(result)
	if len(ids) == 0 {
		return parsed, nil
	}
	if len(ids) > 40 {
		ids = ids[:40]
	}
	byID := map[string]nativeDrama{}
	for _, drama := range parsed {
		if drama.ID != "" && drama.Title != "" && drama.Title != drama.SourceID {
			byID[drama.SourceID] = drama
		}
	}
	out := make([]nativeDrama, 0, len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if drama, ok := byID[id]; ok {
			out = append(out, drama)
			continue
		}
		entry, _ := engine.downloader.hongguoAppDetail(ctx, id)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		drama, ok := hongguoUsableDrama(entry.Drama)
		if ok && drama.SourceID == id {
			out = append(out, drama)
		}
	}
	return out, nil
}

func (downloader *Downloader) hongguoAccountCall(ctx context.Context, method, path string, extra, form url.Values, payload any) (map[string]any, http.Header, error) {
	if err := downloader.ensureHongguoDevice(ctx, ""); err != nil {
		return nil, nil, err
	}
	client := downloader.hongguoClient()
	client.mu.Lock()
	base := client.baseURL
	deviceID, installID := client.state.DeviceID, client.state.InstallID
	deviceToken := client.state.DeviceToken
	ttReq := client.state.TTReq
	storeRegion, storeRegionSrc := client.state.StoreRegion, client.state.StoreRegionSrc
	account := client.account.clone()
	client.mu.Unlock()
	query := hongguoAppQuery(deviceID, installID)
	for key, values := range extra {
		query[key] = append([]string(nil), values...)
	}
	var body []byte
	var err error
	contentType := ""
	if form != nil {
		body = []byte(form.Encode())
		contentType = "application/x-www-form-urlencoded"
	} else if payload != nil {
		body, err = json.Marshal(payload)
		if err != nil {
			return nil, nil, err
		}
		contentType = "application/json; charset=utf-8"
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	request.Header.Set("User-Agent", hongguoAppUserAgent)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-XS-From-Web", "0")
	request.Header.Set("Sdk-Version", "2")
	if deviceToken != "" {
		request.Header.Set("X-TT-DT", deviceToken)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	csrf := account.Cookies["passport_csrf_token"]
	csrfDefault := firstNonEmpty(account.Cookies["passport_csrf_token_default"], csrf)
	cookies := []string{"passport_csrf_token=" + csrf, "passport_csrf_token_default=" + csrfDefault}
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
	for _, name := range []string{"sessionid", "sessionid_ss", "sid_tt", "sid_guard", "uid_tt", "uid_tt_ss", "odin_tt", "ttwid", "multi_sids", "n_mh", "d_ticket"} {
		if value := account.Cookies[name]; value != "" {
			cookies = append(cookies, name+"="+value)
		}
	}
	request.Header.Set("Cookie", strings.Join(cookies, "; "))
	response, err := downloader.doPreparedCatalogRequest(request, 20*time.Second, func(prepared *http.Request) {
		now := time.Now()
		query.Set("_rticket", strconv.FormatInt(now.UnixMilli(), 10))
		prepared.URL.RawQuery = query.Encode() + "&ts=" + strconv.FormatInt(now.Unix(), 10)
		signHongguoRegisteredRequest(prepared, body, now)
	})
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, providerMaxBodyBytes+1))
	if err != nil {
		return nil, nil, err
	}
	result, err := hongguoDecodePassport(content, response.StatusCode)
	return result, response.Header, err
}

func hongguoQRQuery(token string) url.Values {
	cores := runtime.NumCPU()
	if cores < 1 {
		cores = 8
	}
	source := fmt.Sprintf(`{"hardwareConcurrency":%d,"webdriver":false,"chromedriver":false,"shelldriver":false,"plugins":5,"permissions":[{"name":"notifications","state":"prompt"}],"innerHeight":917,"innerWidth":1384,"outerHeight":1012,"outerWidth":1400}`, cores)
	values := url.Values{
		"aid": {"513755"}, "language": {"zh"}, "account_sdk_source": {"web"},
		"account_sdk_source_info": {hex.EncodeToString([]byte(source))},
		"is_from_ttaccountsdk":    {"1"}, "passport_jssdk_version": {"2.4.13"},
		"passport_jssdk_type": {"normal"}, "p_js_v": {"2.4.13"}, "p_js_t": {"pro"},
		"p_zt": {"3.3.5"}, "p_ver": {"1.0.29"}, "p_bd": {"1.0.1.20"},
		"request_host": {"https%3A%2F%2Fhongguoduanju.com"},
		"next":         {hongguoQROrigin + "/"},
		"ts":           {strconv.FormatInt(time.Now().Unix(), 10)},
	}
	if token != "" {
		values.Set("token", token)
	}
	return values
}

func (downloader *Downloader) hongguoWebQRCall(ctx context.Context, path string, query url.Values) (map[string]any, http.Header, error) {
	target, err := url.Parse(hongguoQROrigin + path)
	if err != nil {
		return nil, nil, err
	}
	target.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	request.Header.Set("User-Agent", hongguoQRUserAgent)
	request.Header.Set("Referer", hongguoQROrigin+"/")
	request.Header.Set("Accept", "application/json")
	response, err := downloader.doPreparedCatalogRequest(request, 20*time.Second, nil)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, providerMaxBodyBytes+1))
	if err != nil {
		return nil, response.Header, err
	}
	result, err := hongguoDecodePassport(content, response.StatusCode)
	return result, response.Header, err
}

func hongguoDecodePassport(content []byte, status int) (map[string]any, error) {
	if status != http.StatusOK {
		return nil, fmt.Errorf("红果账号接口 HTTP %d", status)
	}
	if len(content) == 0 || len(content) > providerMaxBodyBytes {
		return nil, errors.New("红果账号接口没有返回数据")
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil || result == nil {
		return nil, errors.New("红果账号接口返回格式异常")
	}
	return result, nil
}
