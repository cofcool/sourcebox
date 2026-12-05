package desktop

import (
	"fmt"
	"strings"
	"testing"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestClipboardTrayGroupsContainTenSequentialEntries(t *testing.T) {
	entries := make([]store.ClipboardEntry, 23)
	for index := range entries {
		entries[index] = store.ClipboardEntry{ID: fmt.Sprint(index + 1)}
	}

	groups := clipboardTrayGroups(entries)
	wantLengths := [5]int{10, 10, 3, 0, 0}
	for index, want := range wantLengths {
		if len(groups[index]) != want {
			t.Fatalf("group %d has %d entries, want %d", index+1, len(groups[index]), want)
		}
	}
	if groups[0][0].ID != "1" || groups[1][0].ID != "11" || groups[2][2].ID != "23" {
		t.Fatalf("clipboard groups are not sequential: %+v", groups)
	}
}

func TestClipboardTrayMenuShowsOnlyPopulatedGroups(t *testing.T) {
	entries := make([]store.ClipboardEntry, 13)
	for index := range entries {
		entries[index] = store.ClipboardEntry{ID: fmt.Sprint(index + 1), Content: fmt.Sprintf("content-%d", index+1)}
	}

	menu := newClipboardTrayMenu(entries, func(string) {}, func() {})
	items := menu.Items()
	if len(items) != 4 {
		t.Fatalf("menu has %d items, want 2 groups, separator, and clear action", len(items))
	}
	if items[0].Label != "1-10" || len(items[0].Submenu) != 10 ||
		items[1].Label != "11-20" || len(items[1].Submenu) != 3 {
		t.Fatalf("populated groups = %+v, %+v", items[0], items[1])
	}

	emptyMenu := newClipboardTrayMenu(nil, func(string) {}, func() {})
	emptyItems := emptyMenu.Items()
	if len(emptyItems) != 1 || emptyItems[0].Label != "清除历史" {
		t.Fatalf("empty clipboard menu = %+v", emptyItems)
	}
}

func TestClipboardTrayEntryLabelsFitWithinWidthLimit(t *testing.T) {
	tests := []struct {
		index   int
		content string
	}{
		{index: 1, content: strings.Repeat("a", 100)},
		{index: 50, content: strings.Repeat("剪贴板", 20)},
	}
	for _, test := range tests {
		label := clipboardMenuLabel(test.index, test.content)
		if width := clipboardTextWidth(label); width > clipboardTrayItemMaxWidth {
			t.Errorf("label width = %d, want <= %d: %q", width, clipboardTrayItemMaxWidth, label)
		}
		if !strings.HasSuffix(label, "…") {
			t.Errorf("long label is not truncated with ellipsis: %q", label)
		}
	}

	if got, want := clipboardMenuLabel(1, "short"), "1. short"; got != want {
		t.Errorf("short label = %q, want %q", got, want)
	}
}
