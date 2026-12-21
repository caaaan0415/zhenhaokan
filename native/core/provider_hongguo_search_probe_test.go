package core

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestProbeHongguoSearchMeiMei(t *testing.T) {
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := engine.downloader
	ctx := context.Background()
	keyword := "我的妹妹不可爱"

	entry, err := d.searchHongguoDramas(ctx, keyword)
	found := false
	for attempt := 0; attempt < 2 && !found; attempt++ {
		if attempt > 0 {
			entry, err = d.searchHongguoDramas(ctx, keyword)
		}
		for _, drama := range entry.Dramas {
			if strings.Contains(drama.DisplayTitle(), "我的妹妹不可爱") {
				found = true
			}
		}
	}
	fmt.Printf("== full search == err=%v warning=%q total=%d hasMore=%v\n", err, entry.Warning, entry.Total, entry.HasMore)
	for _, drama := range entry.Dramas {
		mark := ""
		if strings.Contains(drama.DisplayTitle(), "我的妹妹不可爱") {
			mark = " <== 目标"
		}
		fmt.Printf("  %s | %s | %s | %s%s\n", drama.SourceID, drama.DisplayTitle(), drama.Remark, drama.ReleaseStatus, mark)
	}
	if !found {
		t.Errorf("搜索结果里没有「我的妹妹不可爱」")
	}
	if ct := d.hongguoContentType("7674941488828009497"); ct != "1003" {
		t.Errorf("搜索后合集内容类型应记录为 1003，实际 %q", ct)
	}
	if ct := d.hongguoContentType("7710949750647819288"); ct != "1004" {
		t.Errorf("搜索后普通短剧内容类型应记录为 1004，实际 %q", ct)
	}

	album, albumErr := d.hongguoAppDetail(ctx, "7706880822367767577")
	fmt.Printf("== album detail == err=%v title=%q remark=%q status=%q chapters=%d\n",
		albumErr, album.Drama.DisplayTitle(), album.Drama.Remark, album.Drama.ReleaseStatus, len(album.Chapters))
	for i, chapter := range album.Chapters {
		if i >= 6 {
			break
		}
		fmt.Printf("  ep %s | %s\n", chapter.ID, chapter.Title)
	}
	if albumErr != nil || len(album.Chapters) == 0 {
		t.Errorf("合集详情没有返回分集: %v", albumErr)
	}
	if ct := d.hongguoContentType("7706877105178430489"); ct != "1001" {
		t.Errorf("合集分集内容类型应记录为 1001，实际 %q", ct)
	}

	if len(album.Chapters) > 0 {
		episodeID := strings.TrimPrefix(album.Chapters[0].VideoURL, "hongguo-cenc://")
		media, mediaErr := d.resolveHongguoAppMedia(ctx, episodeID)
		fmt.Printf("== album episode playback == ep=%s err=%v url=%q quality=%d cenc=%v\n",
			episodeID, mediaErr, truncate(media.URL, 100), media.Quality, media.CENCKey != nil)
		if mediaErr != nil {
			t.Errorf("合集分集播放失败: %v", mediaErr)
		}
	}

	normal, normalErr := d.hongguoAppDetail(ctx, "7710949750647819288")
	if normalErr != nil {
		fmt.Printf("== normal detail baseline == err=%v\n", normalErr)
	} else if len(normal.Chapters) > 0 {
		episodeID := strings.TrimPrefix(normal.Chapters[0].VideoURL, "hongguo-cenc://")
		media, mediaErr := d.resolveHongguoAppMedia(ctx, episodeID)
		fmt.Printf("== normal episode playback baseline == ep=%s err=%v url=%q quality=%d cenc=%v\n",
			episodeID, mediaErr, truncate(media.URL, 100), media.Quality, media.CENCKey != nil)
		if mediaErr != nil {
			t.Errorf("普通短剧基线播放失败: %v", mediaErr)
		}
	}
}
