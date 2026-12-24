package core

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestProbeHuangguoFamilyCore(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true")
	}
	previous := buildAllSources
	buildAllSources = "true"
	t.Cleanup(func() { buildAllSources = previous })
	dir := t.TempDir()
	if init := NativeRequest(`{"action":"initialize","directory":"` + dir + `"}`); !strings.Contains(init, `"ok":true`) {
		t.Fatalf("initialize: %s", init[:min(len(init), 200)])
	}
	for _, id := range []string{"huangguoai", "huangguo-video"} {
		catalog := NativeRequest(`{"action":"catalog","source":"` + id + `","page":1,"force":true}`)
		var payload struct {
			Error string `json:"error"`
			Data  struct {
				Items []nativeDrama `json:"items"`
			} `json:"data"`
		}
		json.Unmarshal([]byte(catalog), &payload)
		if len(payload.Data.Items) == 0 {
			t.Logf("%s core catalog: err=%q", id, payload.Error)
			continue
		}
		first := payload.Data.Items[0]
		dramaJSON, _ := json.Marshal(first)
		detail := NativeRequest(`{"action":"detail","drama":` + string(dramaJSON) + `}`)
		var dp struct {
			Error string `json:"error"`
			Data  struct {
				Chapters []Chapter `json:"chapters"`
			} `json:"data"`
		}
		json.Unmarshal([]byte(detail), &dp)
		if len(dp.Data.Chapters) == 0 {
			t.Logf("%s core detail: err=%q", id, dp.Error)
			continue
		}
		chapterJSON, _ := json.Marshal(dp.Data.Chapters[0])
		resolve := NativeRequest(`{"action":"resolve","sequence":1,"drama":` + string(dramaJSON) + `,"chapter":` + string(chapterJSON) + `}`)
		if !strings.Contains(resolve, `"ok":true`) {
			t.Logf("%s core resolve: %s", id, resolve[:min(len(resolve), 300)])
			continue
		}
		t.Logf("%s core chain ok: %s", id, first.Title)
	}
}
