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
		entries, pomodoroTrayState{status: "专注中", remaining: "39:59"}, func() {},
		func() { showCalled = true }, func(string) {}, func() {}, func() { quitCalled = true },
	)
	items := menu.Items()
	if len(items) != 11 {
		t.Fatalf("menu has %d items, want open, timer controls, 2 groups, separators, clear, and exit actions", len(items))
	}
	start := menu.ItemByID("pomodoro-start")
	status := menu.ItemByID("pomodoro-status")
	firstGroup := menu.ItemByID("clipboard-group-1")
	secondGroup := menu.ItemByID("clipboard-group-2")
	if items[0].Label != "打开主窗口" || status == nil || status.Label != "专注中" ||
		status.Subtitle != "剩余: 39:59" || start == nil || start.Label != "开始番茄钟" ||
		firstGroup == nil || firstGroup.Label != "1-10" || len(firstGroup.Submenu) != 10 ||
		secondGroup == nil || secondGroup.Label != "11-20" || len(secondGroup.Submenu) != 3 {
		t.Fatalf("populated tray menu = %+v", items)
	}
	items[0].Click(items[0], nil)
	if !showCalled {
		t.Fatal("open window menu item did not invoke its action")
	}
	exit := menu.ItemByID("clipboard-quit")
	if exit == nil || exit.Label != "退出" {
		t.Fatalf("exit menu item = %+v", exit)
	}
	exit.Click(exit, nil)
	if !quitCalled {
		t.Fatal("exit menu item did not invoke quit")
	}

	emptyMenu := newClipboardTrayMenu(nil, pomodoroTrayState{status: "准备开始", remaining: "40:00"}, func() {},
		func() {}, func(string) {}, func() {}, func() {})
	emptyItems := emptyMenu.Items()
	if len(emptyItems) != 7 || emptyItems[0].Label != "打开主窗口" ||
		emptyMenu.ItemByID("clipboard-clear-history").Label != "清除历史" ||
		emptyMenu.ItemByID("clipboard-quit").Label != "退出" {
		t.Fatalf("empty clipboard menu = %+v", emptyItems)
	}
}

func TestPomodoroTrayStartActionReflectsAvailability(t *testing.T) {
	started := false
	state := pomodoroTrayState{
		status: "已暂停", remaining: "12:34", canStart: true,
		start: func() { started = true },
	}
	menu := newClipboardTrayMenu(nil, state, func() { state.start() }, func() {}, func(string) {}, func() {}, func() {})
	start := menu.ItemByID("pomodoro-start")
	if start == nil || start.Label != "继续番茄钟" || start.Disabled {
		t.Fatalf("paused timer start action = %+v", start)
	}
	start.Click(start, nil)
	if !started {
		t.Fatal("tray start action did not invoke timer callback")
	}

	state.canStart = false
	menu = newClipboardTrayMenu(nil, state, func() { state.start() }, func() {}, func(string) {}, func() {}, func() {})
	if !menu.ItemByID("pomodoro-start").Disabled {
		t.Fatal("start action is enabled while the timer cannot be started")
	}
}

func TestPomodoroTrayUpdatesInPlace(t *testing.T) {
	manager := &ClipboardManager{}
	manager.pomodoro = pomodoroTrayState{status: "准备开始", remaining: "40:00", canStart: true}
	manager.renderedPomodoro = manager.pomodoro
	manager.menu = newClipboardTrayMenu(nil, manager.pomodoro, func() {}, func() {}, func(string) {}, func() {}, func() {})
	menu := manager.menu

	manager.SetPomodoroState("专注中", "39:59", false, func() {})

	if manager.menu != menu {
		t.Fatal("pomodoro update replaced the tray menu")
	}
	status := menu.ItemByID("pomodoro-status")
	start := menu.ItemByID("pomodoro-start")
	if status == nil || status.Label != "专注中" || status.Subtitle != "剩余: 39:59" {
		t.Fatalf("updated pomodoro status = %+v", status)
	}
	if start == nil || start.IsEnabled() {
		t.Fatalf("start action should be disabled while the timer runs: %+v", start)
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
