package core

import "testing"

func TestHongguoSeasonPicksNeighbors(t *testing.T) {
	current := Drama{ID: "hongguo:2", Title: "示例第二季", Name: "示例第二季"}
	found := []Drama{
		{ID: "hongguo:1", Title: "示例第一季", Name: "示例第一季"},
		{ID: "hongguo:3", Title: "示例第三季", Name: "示例第三季"},
	}
	picks := hongguoSeasonPicks(current, found)
	if len(picks) != 3 || picks[0].number != 1 || picks[1].drama.ID != "hongguo:2" || picks[1].unit != "季" || picks[2].number != 3 {
		t.Fatalf("picks = %+v", picks)
	}
}

func TestHongguoSeasonPicksBareTitle(t *testing.T) {
	current := Drama{ID: "hongguo:1", Title: "示例", Name: "示例"}
	found := []Drama{{ID: "hongguo:2", Title: "示例第二季", Name: "示例第二季"}}
	picks := hongguoSeasonPicks(current, found)
	if len(picks) != 2 || picks[0].number != 1 || picks[0].unit != "季" || picks[0].drama.ID != "hongguo:1" || picks[1].number != 2 {
		t.Fatalf("picks = %+v", picks)
	}
}

func TestHongguoSeasonPicksUnrelated(t *testing.T) {
	current := Drama{ID: "hongguo:1", Title: "示例", Name: "示例"}
	found := []Drama{{ID: "hongguo:9", Title: "另一部第二季", Name: "另一部第二季"}}
	if picks := hongguoSeasonPicks(current, found); picks != nil {
		t.Fatalf("picks = %+v", picks)
	}
}

func TestHongguoSeasonPicksOnlyCurrent(t *testing.T) {
	current := Drama{ID: "hongguo:2", Title: "示例第二季", Name: "示例第二季"}
	if picks := hongguoSeasonPicks(current, nil); picks != nil {
		t.Fatalf("picks = %+v", picks)
	}
}
