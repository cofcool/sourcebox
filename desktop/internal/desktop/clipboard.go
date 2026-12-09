package desktop

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/example/thesourcebox-desktop/internal/service"
	"github.com/example/thesourcebox-desktop/internal/store"
	"github.com/example/thesourcebox-desktop/resources"
)

const clipboardTrayItemMaxWidth = 200

type ClipboardManager struct {
	services         *service.Services
	window           *mygo.Window
	tray             *mygo.Tray
	menu             *mygo.Menu
	onEntries        func([]store.ClipboardEntry)
	onError          func(error)
	stopWatch        func()
	entries          []store.ClipboardEntry
	pomodoro         pomodoroTrayState
	renderedPomodoro pomodoroTrayState
}

type pomodoroTrayState struct {
	status    string
	remaining string
	canStart  bool
	start     func()
}

func NewClipboardManager(services *service.Services) *ClipboardManager {
	return &ClipboardManager{services: services}
}

func (m *ClipboardManager) Start(
	window *mygo.Window,
	onEntries func([]store.ClipboardEntry),
	onError func(error),
) error {
	if window == nil {
		return errors.New("clipboard manager requires a main window")
	}
	m.window, m.onEntries, m.onError = window, onEntries, onError
	m.stopWatch = mygo.Clipboard.OnChanged(m.captureCurrent)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if m.stopWatch != nil {
			m.stopWatch()
		}
		if m.tray != nil {
			m.tray.Destroy()
		}
	})
	startErr := m.reload()

	menu := newClipboardTrayMenu(nil, m.pomodoro, m.startTimerFromTray, m.showWindow, m.copy, m.clearFromTray, mygo.App.Quit)
	m.menu = menu
	m.renderedPomodoro = m.pomodoro
	tray, trayErr := mygo.NewTray(mygo.TrayOptions{
		ID:             "sourcebox-clipboard",
		Icon:           resources.TrayIcon,
		IconIsTemplate: true,
		ToolTip:        "剪贴板管理",
		Menu:           menu,
	})
	if trayErr == nil {
		m.tray = tray
	}
	startErr = errors.Join(startErr, trayErr, m.reload())
	m.captureCurrent()
	return startErr
}

func (m *ClipboardManager) Reload() error {
	return m.reload()
}

func (m *ClipboardManager) SetPomodoroState(status, remaining string, canStart bool, start func()) {
	m.pomodoro = pomodoroTrayState{
		status: status, remaining: remaining, canStart: canStart, start: start,
	}
	m.updatePomodoroMenu()
}

func (m *ClipboardManager) UpdateEntry(id, content string) error {
	if _, err := m.services.UpdateClipboardEntry(id, content); err != nil {
		return err
	}
	return m.reload()
}

func (m *ClipboardManager) DeleteEntry(id string) error {
	if err := m.services.DeleteClipboardEntry(id); err != nil {
		return err
	}
	return m.reload()
}

func (m *ClipboardManager) ClearHistory() error {
	if err := m.services.ClearClipboardHistory(); err != nil {
		return err
	}
	return m.reload()
}

func (m *ClipboardManager) captureCurrent() {
	content := mygo.Clipboard.ReadText()
	if strings.TrimSpace(content) == "" {
		return
	}
	if _, err := m.services.SaveClipboardContent(content); err != nil {
		m.reportError(err)
		return
	}
	if err := m.reload(); err != nil {
		m.reportError(err)
	}
}

func (m *ClipboardManager) reload() error {
	entries, err := m.services.ListClipboardEntries()
	if err != nil {
		return err
	}
	m.entries = entries
	m.updateTrayMenu()
	if m.onEntries != nil && m.window != nil {
		m.window.Update(func() {
			m.onEntries(entries)
		})
	}
	return nil
}

func (m *ClipboardManager) updateTrayMenu() {
	if m.tray != nil {
		m.menu = newClipboardTrayMenu(m.entries, m.pomodoro, m.startTimerFromTray, m.showWindow, m.copy, m.clearFromTray, mygo.App.Quit)
		m.renderedPomodoro = m.pomodoro
		m.tray.SetMenu(m.menu)
	}
}

func (m *ClipboardManager) updatePomodoroMenu() {
	if m.menu == nil {
		return
	}
	if item := m.menu.ItemByID("pomodoro-status"); item != nil {
		if m.renderedPomodoro.status != m.pomodoro.status {
			item.SetLabel("番茄钟：" + m.pomodoro.status)
		}
		if m.renderedPomodoro.remaining != m.pomodoro.remaining {
			item.SetSubtitle("剩余 " + m.pomodoro.remaining)
		}
	}
	if item := m.menu.ItemByID("pomodoro-start"); item != nil {
		if pomodoroStartLabel(m.renderedPomodoro.status) != pomodoroStartLabel(m.pomodoro.status) {
			item.SetLabel(pomodoroStartLabel(m.pomodoro.status))
		}
		if m.renderedPomodoro.canStart != m.pomodoro.canStart {
			item.SetEnabled(m.pomodoro.canStart)
		}
	}
	m.renderedPomodoro = m.pomodoro
}

func (m *ClipboardManager) startTimerFromTray() {
	if m.pomodoro.canStart && m.pomodoro.start != nil {
		m.pomodoro.start()
	}
}

func (m *ClipboardManager) copy(content string) {
	if err := mygo.Clipboard.Write(transfer.TextData(content)); err != nil {
		m.reportError(err)
	}
}

func (m *ClipboardManager) showWindow() {
	if m.window != nil {
		m.window.Show()
	}
}

func (m *ClipboardManager) clearFromTray() {
	if err := m.ClearHistory(); err != nil {
		m.reportError(err)
	}
}

func (m *ClipboardManager) reportError(err error) {
	if m.onError != nil && m.window != nil {
		m.window.Update(func() {
			m.onError(err)
		})
	}
}

func clipboardTrayGroups(entries []store.ClipboardEntry) [5][]store.ClipboardEntry {
	var groups [5][]store.ClipboardEntry
	for index := range groups {
		start := index * 10
		if start >= len(entries) {
			continue
		}
		end := min(start+10, len(entries))
		groups[index] = entries[start:end]
	}
	return groups
}

func newClipboardTrayMenu(
	entries []store.ClipboardEntry,
	pomodoro pomodoroTrayState,
	startTimer func(),
	showWindow func(),
	copyContent func(string),
	clearHistory func(),
	quit func(),
) *mygo.Menu {
	groups := clipboardTrayGroups(entries)
	items := make([]*mygo.MenuItem, 0, 11)
	items = append(items, &mygo.MenuItem{
		ID:    "clipboard-show-window",
		Label: "打开主窗口",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			showWindow()
		},
	})
	items = append(items, mygo.Separator(), &mygo.MenuItem{
		ID:       "pomodoro-start",
		Label:    pomodoroStartLabel(pomodoro.status),
		Disabled: !pomodoro.canStart,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if startTimer != nil {
				startTimer()
			}
		},
	}, &mygo.MenuItem{
		ID:       "pomodoro-status",
		Label:    pomodoro.status,
		Subtitle: "剩余: " + pomodoro.remaining,
		Disabled: true,
	})
	if len(entries) > 0 {
		items = append(items, mygo.Separator())
	}
	for groupIndex, group := range groups {
		if len(group) == 0 {
			continue
		}
		start := groupIndex*10 + 1
		end := start + 9
		children := make([]*mygo.MenuItem, 0, 10)
		for index, entry := range group {
			entry := entry
			label := clipboardMenuLabel(start+index, entry.Content)
			children = append(children, &mygo.MenuItem{
				ID:    "clipboard-entry-" + entry.ID,
				Label: label,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					copyContent(entry.Content)
				},
			})
		}
		items = append(items, &mygo.MenuItem{
			ID:      fmt.Sprintf("clipboard-group-%d", groupIndex+1),
			Label:   fmt.Sprintf("%d-%d", start, end),
			Submenu: children,
		})
	}
	if len(entries) > 0 {
		items = append(items, mygo.Separator())
	}
	items = append(items, &mygo.MenuItem{
		ID:    "clipboard-clear-history",
		Label: "清除历史",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			clearHistory()
		},
	})
	items = append(items, mygo.Separator(), &mygo.MenuItem{
		ID:    "clipboard-quit",
		Label: "退出",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			quit()
		},
	})
	return mygo.NewMenu(items)
}

func pomodoroStartLabel(status string) string {
	if status == "已暂停" {
		return "继续番茄钟"
	}
	return "开始番茄钟"
}

func clipboardMenuLabel(index int, content string) string {
	content = strings.Join(strings.Fields(content), " ")
	prefix := fmt.Sprintf("%d. ", index)
	availableWidth := clipboardTrayItemMaxWidth - clipboardTextWidth(prefix)
	if clipboardTextWidth(content) <= availableWidth {
		return prefix + content
	}
	const ellipsis = "…"
	contentWidth := availableWidth - clipboardTextWidth(ellipsis)
	var label strings.Builder
	label.WriteString(prefix)
	for _, character := range content {
		characterWidth := clipboardRuneWidth(character)
		if contentWidth < characterWidth {
			break
		}
		label.WriteRune(character)
		contentWidth -= characterWidth
	}
	label.WriteString(ellipsis)
	return strings.TrimRight(label.String(), " ")
}

func clipboardTextWidth(text string) int {
	width := 0
	for _, character := range text {
		width += clipboardRuneWidth(character)
	}
	return width
}

func clipboardRuneWidth(character rune) int {
	if unicode.Is(unicode.Mn, character) || unicode.Is(unicode.Me, character) {
		return 0
	}
	if character <= unicode.MaxASCII {
		return 7
	}
	return 14
}
