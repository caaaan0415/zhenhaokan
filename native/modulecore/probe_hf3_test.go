package modulecore

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestProbeHuangguoFamilySegments(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true")
	}
	dir := t.TempDir()
	NativeRequest(`{"action":"initialize","directory":"` + dir + `","cache":"` + dir + `/cache","downloads":"` + dir + `/downloads"}`)
	quote := func(v string) string { raw, _ := json.Marshal(v); return string(raw) }
	client := &http.Client{}

	for _, id := range []string{"huangguoai", "huangguo-video"} {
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
		if err := json.Unmarshal([]byte(catalog), &payload); err != nil || len(payload.Data.Items) == 0 {
			t.Logf("%s catalog: err=%q", id, payload.Error)
			continue
		}
		first := payload.Data.Items[0]
		dramaJSON := `{"id":` + quote(first.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(first.Title) + `}`
		detail := NativeRequest(`{"action":"detail","source":"` + id + `","drama":` + dramaJSON + `}`)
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
		if len(dp.Data.Chapters) == 0 {
			t.Logf("%s detail: err=%q", id, dp.Error)
			continue
		}
		ch := dp.Data.Chapters[0]
		chapterJSON := `{"id":` + quote(ch.ID) + `,"source":` + quote(first.Source) + `,"title":` + quote(ch.Title) + `,"videoUrl":` + quote(ch.VideoURL) + `}`
		resolve := NativeRequest(`{"action":"resolve","source":"` + id + `","sequence":1,"drama":` + dramaJSON + `,"chapter":` + chapterJSON + `}`)
		var rp struct {
			Error string `json:"error"`
			Data  struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(resolve), &rp); err != nil || rp.Error != "" {
			t.Logf("%s resolve: err=%q", id, rp.Error)
			continue
		}
		req, _ := http.NewRequest("GET", rp.Data.URL, nil)
		for k, v := range rp.Data.Headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Logf("%s playlist fetch: %v", id, err)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		t.Logf("%s playlist: HTTP %d, %d bytes, head=%s", id, resp.StatusCode, len(body), strings.ReplaceAll(string(body[:min(len(body), 120)]), "\n", " "))
		lines := strings.Split(string(body), "\n")
		var segment string
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				segment = trimmed
				break
			}
		}
		if segment == "" {
			t.Logf("%s: no segment in playlist", id)
			continue
		}
		if !strings.HasPrefix(segment, "http") {
			segment = strings.TrimSuffix(rp.Data.URL, "/") + "/" + strings.TrimLeft(segment, "/")
		}
		segReq, _ := http.NewRequest("GET", segment, nil)
		for k, v := range rp.Data.Headers {
			segReq.Header.Set(k, v)
		}
		segResp, err := client.Do(segReq)
		if err != nil {
			t.Logf("%s segment fetch: %v (%s)", id, err, segment[:min(len(segment), 90)])
			continue
		}
		head, _ := io.ReadAll(io.LimitReader(segResp.Body, 512))
		segResp.Body.Close()
		t.Logf("%s segment: HTTP %d, %d bytes head=%s url=%s", id, segResp.StatusCode, len(head), strings.ReplaceAll(string(head[:min(len(head), 40)]), "\n", " "), segment[:min(len(segment), 90)])
	}
}
