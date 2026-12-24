package modulecore

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestProbeHuangguoFamilyPlayback(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true to touch the live huangguo modules")
	}
	dir := t.TempDir()
	if init := NativeRequest(`{"action":"initialize","directory":"` + dir + `","cache":"` + dir + `/cache","downloads":"` + dir + `/downloads"}`); !strings.Contains(init, `"ok":true`) {
		t.Fatalf("initialize failed: %s", init)
	}
	for _, id := range []string{"huangguoai", "huangguo-video"} {
		categories := NativeRequest(`{"action":"categories","source":"` + id + `","force":true}`)
		t.Logf("%s categories: %s", id, categories[:min(len(categories), 240)])
		catalog := NativeRequest(`{"action":"catalog","source":"` + id + `","page":1,"force":true}`)
		var payload struct {
			Error string `json:"error"`
			Data  struct {
				Items []struct {
					ID     string `json:"id"`
					Title  string `json:"title"`
					Source string `json:"source"`
				} `json:"items"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(catalog), &payload); err != nil {
			t.Errorf("%s catalog parse: %v", id, err)
			continue
		}
		if payload.Error != "" || len(payload.Data.Items) == 0 {
			t.Errorf("%s catalog failed: err=%q items=%d", id, payload.Error, len(payload.Data.Items))
			continue
		}
		first := payload.Data.Items[0]
		quote := func(v string) string { raw, _ := json.Marshal(v); return string(raw) }
		dramaJSON := `{"id":` + quote(first.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(first.Title) + `}`
		detail := NativeRequest(`{"action":"detail","source":"` + id + `","drama":` + dramaJSON + `}`)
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
		if err := json.Unmarshal([]byte(detail), &detailPayload); err != nil {
			t.Errorf("%s detail parse: %v", id, err)
			continue
		}
		if detailPayload.Error != "" || len(detailPayload.Data.Chapters) == 0 {
			t.Errorf("%s detail failed: err=%q chapters=%d", id, detailPayload.Error, len(detailPayload.Data.Chapters))
			continue
		}
		chapter := detailPayload.Data.Chapters[0]
		chapterJSON := `{"id":` + quote(chapter.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(chapter.Title) + `,"videoUrl":` + quote(chapter.VideoURL) + `}`
		resolve := NativeRequest(`{"action":"resolve","source":"` + id + `","sequence":1,"drama":` + dramaJSON + `,"chapter":` + chapterJSON + `}`)
		if !strings.Contains(resolve, `"ok":true`) {
			t.Errorf("%s resolve failed: %s", id, resolve[:min(len(resolve), 400)])
			continue
		}
		t.Logf("%s chain ok: %s / %d chapters / resolve ok", id, first.Title, len(detailPayload.Data.Chapters))
	}
}
