package desktop

import (
	"testing"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestMergeActionGroupsDeduplicatesAndSortsByStartDescending(t *testing.T) {
	got := mergeActionGroups(
		[]store.SourceboxActionSummary{
			{ID: "older", Start: "2026-12-06 09:00:00"},
			{ID: "shared", Start: "2026-12-07 10:00:00"},
		},
		[]store.SourceboxActionSummary{
			{ID: "shared", Start: "2026-12-07 10:00:00"},
			{ID: "newer", Start: "2026-12-07 11:00:00"},
		},
	)

	if len(got) != 3 || got[0].ID != "newer" || got[1].ID != "shared" || got[2].ID != "older" {
		t.Fatalf("merged actions = %+v, want newer, shared, older", got)
	}
}
