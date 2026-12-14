package core

import (
	"fmt"
	"testing"
)

func TestContinueRecommendationKeepsCursor(t *testing.T) {
	state := nativeRecommendationState{
		Query:   hongguoRecommendationQuery{Genre: "recommend", Offset: 18, SessionID: "session", Seen: []string{"hongguo:1"}},
		HasMore: true,
	}
	next := continueRecommendation(state, true, true, "recommend")
	if next.Query.Offset != 18 || next.Query.SessionID != "session" || len(next.Query.Seen) != 1 || next.Query.Seen[0] != "hongguo:1" {
		t.Fatalf("刷新不应回到第一页: %+v", next.Query)
	}

	done := state
	done.HasMore = false
	restarted := continueRecommendation(done, true, true, "recommend")
	if restarted.Query.Offset != 0 || restarted.Query.SessionID != "" || len(restarted.Query.Seen) != 1 || !restarted.HasMore {
		t.Fatalf("推荐走完后应换新会话并保留已看过的剧: %+v", restarted.Query)
	}

	fresh := continueRecommendation(nativeRecommendationState{}, false, true, "comic_series")
	if fresh.Query.Genre != "comic_series" || fresh.Query.Offset != 0 || !fresh.HasMore {
		t.Fatalf("首次推荐应从第一页开始: %+v", fresh)
	}
}

func TestRecommendationSeenIDsAppendsAndCaps(t *testing.T) {
	got := recommendationSeenIDs([]string{"a", "b", "a", ""}, []nativeDrama{{ID: "b"}, {ID: "c"}, {ID: ""}})
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("已看过的剧应追加且去重: %#v", got)
	}
	prior := make([]string, 540)
	for i := range prior {
		prior[i] = fmt.Sprintf("id-%d", i)
	}
	capped := recommendationSeenIDs(prior, []nativeDrama{{ID: "new"}})
	if len(capped) != 540 || capped[0] != "id-1" || capped[len(capped)-1] != "new" {
		t.Fatalf("已看列表应只保留最近 540 条: len=%d first=%s last=%s", len(capped), capped[0], capped[len(capped)-1])
	}
}
