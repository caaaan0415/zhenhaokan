package modulecore

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestProbeHuangguoVideoRetry(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true")
	}
	dir := t.TempDir()
	NativeRequest(`{"action":"initialize","directory":"` + dir + `","cache":"` + dir + `/cache","downloads":"` + dir + `/downloads"}`)
	quote := func(v string) string { raw, _ := json.Marshal(v); return string(raw) }

	for attempt := 1; attempt <= 3; attempt++ {
		catalog := NativeRequest(`{"action":"catalog","source":"huangguo-video","page":1,"force":true}`)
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
		json.Unmarshal([]byte(catalog), &payload)
		if len(payload.Data.Items) == 0 {
			t.Logf("attempt %d: catalog err=%q", attempt, payload.Error)
			time.Sleep(8 * time.Second)
			continue
		}
		first := payload.Data.Items[0]
		dramaJSON := `{"id":` + quote(first.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(first.Title) + `}`
		detail := NativeRequest(`{"action":"detail","source":"huangguo-video","drama":` + dramaJSON + `}`)
		var dp struct {
			Error string `json:"error"`
			Data  struct {
				Chapters []struct {
					ID       string `json:"id"`
					Title    string `json:"title"`
					VideoURL string `json:"videoUrl"`
				} `json:"chapters"`
			} `json:"data"`
		}
		json.Unmarshal([]byte(detail), &dp)
		t.Logf("attempt %d: catalog ok (%s), detail err=%q chapters=%d", attempt, first.Title, dp.Error, len(dp.Data.Chapters))
		if len(dp.Data.Chapters) > 0 {
			ch := dp.Data.Chapters[0]
			chapterJSON := `{"id":` + quote(ch.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(ch.Title) + `,"videoUrl":` + quote(ch.VideoURL) + `}`
			resolve := NativeRequest(`{"action":"resolve","source":"huangguo-video","sequence":1,"drama":` + dramaJSON + `,"chapter":` + chapterJSON + `}`)
			t.Logf("resolve: %s", resolve[:min(len(resolve), 500)])
			break
		}
		time.Sleep(8 * time.Second)
	}

	aiCatalog := NativeRequest(`{"action":"catalog","source":"huangguoai","page":1,"force":true}`)
	var ap struct {
		Data struct {
			Items []struct {
				ID     string `json:"id"`
				Title  string `json:"title"`
				Source string `json:"source"`
			} `json:"items"`
		} `json:"data"`
	}
	json.Unmarshal([]byte(aiCatalog), &ap)
	if len(ap.Data.Items) > 0 {
		first := ap.Data.Items[0]
		dramaJSON := `{"id":` + quote(first.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(first.Title) + `}`
		detail := NativeRequest(`{"action":"detail","source":"huangguoai","drama":` + dramaJSON + `}`)
		var dp struct {
			Data struct {
				Chapters []struct {
					ID       string `json:"id"`
					Title    string `json:"title"`
					VideoURL string `json:"videoUrl"`
				} `json:"chapters"`
			} `json:"data"`
		}
		json.Unmarshal([]byte(detail), &dp)
		if len(dp.Data.Chapters) > 0 {
			ch := dp.Data.Chapters[0]
			chapterJSON := `{"id":` + quote(ch.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(ch.Title) + `,"videoUrl":` + quote(ch.VideoURL) + `}`
			resolve := NativeRequest(`{"action":"resolve","source":"huangguoai","sequence":1,"drama":` + dramaJSON + `,"chapter":` + chapterJSON + `}`)
			t.Logf("huangguoai resolve: %s", resolve[:min(len(resolve), 600)])
		}
	}
}
