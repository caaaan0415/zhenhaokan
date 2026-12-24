package modulecore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBundledHuangguoOldCarriesStaleTokenPatch(t *testing.T) {
	bundled, failures := readBundledModules()
	if len(failures) > 0 {
		t.Fatalf("bundled modules invalid: %v", failures)
	}
	module, ok := bundled["huangguo-old"]
	if !ok {
		t.Fatal("huangguo-old 不在内置模块里")
	}
	if module.manifest.Version != "1.0.1" {
		t.Fatalf("huangguo-old 版本为 %q，应为 1.0.1", module.manifest.Version)
	}
	if !strings.Contains(string(module.code), `"5009"`) {
		t.Fatal("huangguo-old 缺少 5009 令牌自愈补丁")
	}
}

func TestProbeHuangguoOldLive(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true to touch the live huangguo-old API")
	}
	dir := t.TempDir()
	session := map[string]any{
		"version":   1,
		"scope":     "https://dr6skssi3nxbk.cloudfront.net",
		"deviceId":  "AAAAAAAAAAAAAAAA" + "1700000000000",
		"token":     "stale-token-value",
		"protocol":  map[string]any{"interfaceKey": "65dc07d1b7915c6b2937432b091837a7", "paramKey": "BxJand%xf5h3sycH", "paramIV": "BxJand%xf5h3sycH"},
		"updatedAt": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
	}
	body, _ := json.Marshal(session)
	if err := os.WriteFile(filepath.Join(dir, "module-huangguo-old-huangguo-session.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	if init := NativeRequest(`{"action":"initialize","directory":"` + dir + `","cache":"` + dir + `/cache","downloads":"` + dir + `/downloads"}`); !strings.Contains(init, `"ok":true`) {
		t.Fatalf("initialize failed: %s", init)
	}

	categories := NativeRequest(`{"action":"categories","source":"huangguo-old","force":true}`)
	if !strings.Contains(categories, `"ok":true`) {
		t.Fatalf("categories failed: %s", categories[:min(len(categories), 300)])
	}

	// 残留的失效令牌应被 5009 自愈清掉并重登，而不是整源卡死。
	catalog := NativeRequest(`{"action":"catalog","source":"huangguo-old","page":1,"force":true}`)
	var payload struct {
		Error string `json:"error"`
		Data  struct {
			Items []struct {
				ID     string `json:"id"`
				Title  string `json:"title"`
				Cover  string `json:"cover"`
				Source string `json:"source"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(catalog), &payload); err != nil {
		t.Fatalf("catalog parse: %v", err)
	}
	if payload.Error != "" || len(payload.Data.Items) == 0 {
		t.Fatalf("stale-token catalog failed: err=%q items=%d", payload.Error, len(payload.Data.Items))
	}
	first := payload.Data.Items[0]

	quote := func(value string) string { raw, _ := json.Marshal(value); return string(raw) }
	dramaJSON := `{"id":` + quote(first.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(first.Title) + `,"cover":` + quote(first.Cover) + `}`
	cover := NativeRequest(`{"action":"cover","source":"huangguo-old","drama":` + dramaJSON + `,"force":true}`)
	if !strings.Contains(cover, `"ok":true`) {
		t.Fatalf("cover failed: %s", cover[:min(len(cover), 300)])
	}

	detail := NativeRequest(`{"action":"detail","source":"huangguo-old","drama":` + dramaJSON + `}`)
	var detailPayload struct {
		Error string `json:"error"`
		Data  struct {
			Chapters []struct {
				ID       string `json:"id"`
				Title    string `json:"title"`
				VideoURL string `json:"videoUrl"`
			} `json:"chapters"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(detail), &detailPayload); err != nil || detailPayload.Error != "" || len(detailPayload.Data.Chapters) == 0 {
		t.Fatalf("detail failed: err=%q chapters=%d", detailPayload.Error, len(detailPayload.Data.Chapters))
	}
	chapter := detailPayload.Data.Chapters[0]
	chapterJSON := `{"id":` + quote(chapter.ID) + `,"source":"huangguo-old","title":` + quote(chapter.Title) + `,"videoUrl":` + quote(chapter.VideoURL) + `}`
	resolve := NativeRequest(`{"action":"resolve","source":"huangguo-old","sequence":1,"drama":` + dramaJSON + `,"chapter":` + chapterJSON + `}`)
	if !strings.Contains(resolve, `"ok":true`) {
		t.Fatalf("resolve failed: %s", resolve[:min(len(resolve), 400)])
	}
	t.Logf("huangguo-old live chain ok: %s / cover ok / %d chapters / resolve ok", first.Title, len(detailPayload.Data.Chapters))
}