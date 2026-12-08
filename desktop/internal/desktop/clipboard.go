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
	services  *service.Services
	window    *mygo.Window
	tray      *mygo.Tray
	onEntries func([]store.ClipboardEntry)
	onError   func(error)
	stopWatch func()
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

	menu := newClipboardTrayMenu(nil, m.showWindow, m.copy, m.clearFromTray, mygo.App.Quit)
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
	if m.tray != nil {
		m.tray.SetMenu(newClipboardTrayMenu(entries, m.showWindow, m.copy, m.clearFromTray, mygo.App.Quit))
	}
	if m.onEntries != nil && m.window != nil {
		m.window.Update(func() {
			m.onEntries(entries)
		})
	}
	return nil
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
	showWindow func(),
	copyContent func(string),
	clearHistory func(),
	quit func(),
) *mygo.Menu {
	groups := clipboardTrayGroups(entries)
	items := make([]*mygo.MenuItem, 0, 8)
	items = append(items, &mygo.MenuItem{
		ID:    "clipboard-show-window",
		Label: "打开主窗口",
		Click: func(*mygo.MenuItem, *mygo.Window) {
			showWindow()
		},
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
