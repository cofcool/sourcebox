package desktop

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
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

	showCalled, quitCalled := false, false
	menu := newClipboardTrayMenu(
		entries, func() { showCalled = true }, func(string) {}, func() {}, func() { quitCalled = true },
	)
	items := menu.Items()
	if len(items) != 8 {
		t.Fatalf("menu has %d items, want open, 2 groups, separators, clear, and exit actions", len(items))
	}
	if items[0].Label != "打开主窗口" || items[2].Label != "1-10" || len(items[2].Submenu) != 10 ||
		items[3].Label != "11-20" || len(items[3].Submenu) != 3 {
		t.Fatalf("populated tray menu = %+v", items)
	}
	items[0].Click(items[0], nil)
	if !showCalled {
		t.Fatal("open window menu item did not invoke its action")
	}
	if items[7].Label != "退出" {
		t.Fatalf("exit menu item = %+v", items[7])
	}
	items[7].Click(items[7], nil)
	if !quitCalled {
		t.Fatal("exit menu item did not invoke quit")
	}

	emptyMenu := newClipboardTrayMenu(nil, func() {}, func(string) {}, func() {}, func() {})
	emptyItems := emptyMenu.Items()
	if len(emptyItems) != 4 || emptyItems[0].Label != "打开主窗口" ||
		emptyItems[1].Label != "清除历史" || emptyItems[3].Label != "退出" {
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

func TestClipboardListRowDetectsDoubleClick(t *testing.T) {
	selected := -1
	state := ui.ListState{
		Selected: &selected,
		Label:    func(int) string { return "clipboard entry" },
	}
	doubleClicked := false
	tester := ui.NewTester(func(c *ui.Context) {
		ui.List(c, &state, 1, func(int) {
			row := ui.Row(c).FillWidth().Padding(12).Children(func() {
				ui.Text(c, "clipboard entry")
			})
			if row.RowDoubleClicked() {
				doubleClicked = true
			}
		}).FillWidth().Height(100)
	}, 320, 180)

	tester.Frame()
	entry, found := tester.Find("clipboard entry")
	if !found {
		t.Fatal("clipboard entry was not rendered")
	}
	tester.ClickAt(entry.X+2, entry.Y+2)
	tester.Frame()
	tester.ClickAt(entry.X+2, entry.Y+2)
	tester.Frame()

	if !doubleClicked {
		t.Fatal("clipboard list row did not report its double click")
	}
}
