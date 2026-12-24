package core

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestProbeHongguoDanmakuPlaybackStart(t *testing.T) {
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	d := engine.downloader
	ctx := context.Background()

	detail, detailErr := d.hongguoAppDetail(ctx, "7529395054750747710")
	if detailErr != nil || len(detail.Chapters) == 0 {
		t.Fatalf("detail failed: %v", detailErr)
	}
	drama := nativeNormalize(detail.Drama)
	chapter := detail.Chapters[0]
	resolveInput := nativeInput{
		Action: "resolve", Drama: drama, Chapter: chapter, Index: 1, Quality: 0, Sequence: 900,
	}
	resolveStart := time.Now()
	plan, resolveErr := engine.nativeResolve(ctx, resolveInput)
	fmt.Printf("== resolve == err=%v in %v session=%s danmakuId=%q\n",
		resolveErr, time.Since(resolveStart).Round(time.Millisecond), plan.Session, plan.DanmakuID)
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}

	preloadChapter := chapter
	if len(detail.Chapters) > 1 {
		preloadChapter = detail.Chapters[1]
	}

	type outcome struct {
		label  string
		err    error
		elapsed time.Duration
	}
	results := make(chan outcome, 4)

	// cover：publishArtwork 在 load ok 时立刻发起（前台请求）。
	go func() {
		start := time.Now()
		_, coverErr := engine.loadCover(ctx, drama, false)
		results <- outcome{label: "cover", err: coverErr, elapsed: time.Since(start)}
	}()

	// 首条弹幕：开播后第一个 tick 发起（后台低优先级，10 秒预算）。
	go func() {
		time.Sleep(300 * time.Millisecond)
		start := time.Now()
		input := nativeInput{
			Action: "danmaku", Session: "probe:danmaku", Sequence: 100,
			PlaybackSession: plan.Session, StartMS: 0, DurationMS: 300000,
		}
		readCtx, finish, beginErr := engine.beginRead(ctx, input)
		if beginErr != nil {
			results <- outcome{label: "danmaku#1", err: beginErr, elapsed: time.Since(start)}
			return
		}
		defer finish()
		page, danmakuErr := engine.nativeDanmaku(readCtx, input)
		results <- outcome{label: "danmaku#1", err: danmakuErr, elapsed: time.Since(start)}
		if danmakuErr == nil {
			fmt.Printf("   danmaku#1 items=%d nextMs=%d\n", len(page.Items), page.NextMS)
		}
	}()

	// 预加载：schedulePreload 睡 2 秒后发起（后台低优先级，15 秒预算）。
	go func() {
		time.Sleep(2 * time.Second)
		start := time.Now()
		input := nativeInput{
			Action: "preload", Drama: drama, Chapter: preloadChapter, Index: 2, Quality: 0,
			Session: "probe:preload", Sequence: 101,
		}
		readCtx, finish, beginErr := engine.beginRead(ctx, input)
		if beginErr != nil {
			results <- outcome{label: "preload", err: beginErr, elapsed: time.Since(start)}
			return
		}
		defer finish()
		_, preloadErr := engine.nativePreload(readCtx, input)
		results <- outcome{label: "preload", err: preloadErr, elapsed: time.Since(start)}
	}()

	for i := 0; i < 3; i++ {
		select {
		case item := <-results:
			fmt.Printf("== %s == err=%v in %v\n", item.label, item.err, item.elapsed.Round(time.Millisecond))
		case <-time.After(40 * time.Second):
			t.Fatal("probe timed out")
		}
	}

	// 弹幕失败后的重试：预加载结束后再请求一次（App 每 2 秒节流重试）。
	time.Sleep(500 * time.Millisecond)
	retryStart := time.Now()
	readCtx, finish, beginErr := engine.beginRead(ctx, nativeInput{
		Action: "danmaku", Session: "probe:danmaku", Sequence: 102,
		PlaybackSession: plan.Session, StartMS: 0, DurationMS: 300000,
	})
	if beginErr != nil {
		t.Fatal(beginErr)
	}
	page, retryErr := engine.nativeDanmaku(readCtx, nativeInput{
		Action: "danmaku", PlaybackSession: plan.Session, StartMS: 0, DurationMS: 300000,
	})
	finish()
	fmt.Printf("== danmaku retry == err=%v in %v items=%d\n", retryErr, time.Since(retryStart).Round(time.Millisecond), len(page.Items))
}