package core

import (
	"testing"
)

func TestModuleSearchUsesSiteSearcher(t *testing.T) {
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer engine.downloads.close()
	for _, source := range []string{"huangju", "dsd", "beabox", "hanime1"} {
		result, err := engine.moduleCatalog(nativeInput{Source: source, Query: "三"})
		if err != nil {
			t.Fatalf("%s search failed: %v", source, err)
		}
		if result.LocalSearch || len(result.Items) == 0 {
			t.Errorf("%s search fell back to local filter: local=%v items=%d", source, result.LocalSearch, len(result.Items))
		}
	}
	local, err := engine.moduleCatalog(nativeInput{Source: "huangguo-video", Query: "三"})
	if err != nil {
		t.Fatalf("huangguo-video search failed: %v", err)
	}
	if !local.LocalSearch {
		t.Errorf("huangguo-video has no site search, expected local filter hint")
	}
}
