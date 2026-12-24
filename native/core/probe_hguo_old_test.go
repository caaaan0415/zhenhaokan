package core

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestHuangguoOldModuleSourceAlias(t *testing.T) {
	previous := buildAllSources
	buildAllSources = "true"
	t.Cleanup(func() { buildAllSources = previous })
	if canonicalProviderSource("huangguo-old") != sourceCloudFront || canonicalProviderSource("cloudfront") != sourceCloudFront {
		t.Fatalf("huangguo-old/cloudfront 应归一到 %q", sourceCloudFront)
	}
	drama := nativeDrama{ID: "huangguo-old:6b1f8e587738a7a949d62295", Source: "huangguo-old"}
	moduleID, ok := moduleDramaSource(drama)
	if !ok || moduleID != "huangguo-old" {
		t.Fatalf("huangguo-old 剧集应走模块站源，得到 %q %v", moduleID, ok)
	}
	if !nativeDramaAvailable(drama) {
		t.Fatal("huangguo-old 剧集应判定为可用")
	}
	chapter := Chapter{ID: "huangguo-old:6b1f8e587738a7a949d62295:6b1f8e597738a7a949d62296", Source: "huangguo-old"}
	if !nativeChapterAvailable(drama, chapter) {
		t.Fatal("huangguo-old 分集应判定为可用")
	}
	if source, _, valid := splitProviderDramaID("cloudfront:6b1f8e587738a7a949d62295"); !valid || source != sourceCloudFront {
		t.Fatalf("旧 cloudfront 剧集 ID 应仍可解析，得到 %q %v", source, valid)
	}
}

func TestProbeHuangguoOldCoreChain(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true to touch the live huangguo-old API")
	}
	previous := buildAllSources
	buildAllSources = "true"
	t.Cleanup(func() { buildAllSources = previous })

	dir := t.TempDir()
	if init := NativeRequest(`{"action":"initialize","directory":"` + dir + `"}`); !strings.Contains(init, `"ok":true`) {
		t.Fatalf("initialize failed: %s", init[:min(len(init), 300)])
	}
	catalog := NativeRequest(`{"action":"catalog","source":"cloudfront","page":1,"force":true}`)
	var payload struct {
		Error string `json:"error"`
		Data  struct {
			Items []nativeDrama `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(catalog), &payload); err != nil {
		t.Fatalf("catalog parse: %v", err)
	}
	if payload.Error != "" || len(payload.Data.Items) == 0 {
		t.Fatalf("catalog failed: err=%q items=%d", payload.Error, len(payload.Data.Items))
	}
	first := payload.Data.Items[0]
	dramaJSON, _ := json.Marshal(first)

	detail := NativeRequest(`{"action":"detail","drama":` + string(dramaJSON) + `}`)
	var detailPayload struct {
		Error string `json:"error"`
		Data  struct {
			Chapters []Chapter `json:"chapters"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(detail), &detailPayload); err != nil {
		t.Fatalf("detail parse: %v", err)
	}
	if detailPayload.Error != "" || len(detailPayload.Data.Chapters) == 0 {
		t.Fatalf("detail failed: err=%q chapters=%d", detailPayload.Error, len(detailPayload.Data.Chapters))
	}
	chapterJSON, _ := json.Marshal(detailPayload.Data.Chapters[0])
	resolve := NativeRequest(`{"action":"resolve","sequence":1,"drama":` + string(dramaJSON) + `,"chapter":` + string(chapterJSON) + `}`)
	if !strings.Contains(resolve, `"ok":true`) {
		t.Fatalf("resolve failed: %s", resolve[:min(len(resolve), 400)])
	}
	t.Logf("huangguo-old core chain ok: %s / %d chapters / resolve ok", first.Title, len(detailPayload.Data.Chapters))
}