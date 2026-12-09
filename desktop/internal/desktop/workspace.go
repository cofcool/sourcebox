package desktop

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/example/thesourcebox-desktop/internal/app"
	"github.com/example/thesourcebox-desktop/internal/service"
	"github.com/example/thesourcebox-desktop/internal/store"
)

type Workspace struct {
	services                  *service.Services
	page                      string
	message                   string
	syncMessage               string
	startupSyncStarted        bool
	lastErrorToast            string
	windowTitle               string
	backend                   string
	username                  string
	password                  string
	backendStatus             string
	sourceboxCLIPath          string
	sourceboxCLIPathLoaded    bool
	cliToolIDs                []string
	cliToolArguments          map[string][]service.CLIToolArgument
	cliToolArgumentsLoaded    map[string]bool
	cliToolArgumentsLoading   map[string]bool
	cliToolArgumentsError     map[string]string
	cliToolValues             map[string]map[string]*string
	cliToolOutput             string
	cliToolRunning            bool
	cliToolRunID              uint64
	cliToolTerminalID         string
	cliTerminal               *terminal.Terminal
	recommendedCommandIDs     []string
	commandQuery              string
	commandRecommendedOnly    bool
	commandSearchKey          string
	commandSearchResults      []store.SourceboxCommand
	commandSearchError        string
	commandDialogOpen         bool
	commandDialog             store.SourceboxCommand
	commandDialogCommand      string
	commandDialogAlias        string
	commandAliasStored        bool
	commandAliasStateError    string
	commandDialogTags         string
	commandDialogRemark       string
	commandTerminal           *terminal.Terminal
	commandTerminalRunning    bool
	commandTerminalStatus     string
	commandTerminalRunID      uint64
	textEditor                textEditorState
	clipboardManager          *ClipboardManager
	clipboardEntries          []store.ClipboardEntry
	clipboardList             ui.ListState
	clipboardSelected         int
	clipboardEditOpen         bool
	clipboardEditID           string
	clipboardEditContent      string
	clipboardClearOpen        bool
	actionSearchType          string
	actionSearchCategory      string
	actionSearchState         string
	actionSearchStartFrom     actionSearchDateFilter
	actionSearchStartTo       actionSearchDateFilter
	actionSearchEndFrom       actionSearchDateFilter
	actionSearchEndTo         actionSearchDateFilter
	actionSearchQuery         string
	actionSearchSortField     string
	actionSearchAscending     bool
	actionSearchResults       []store.SourceboxActionSummary
	actionSearchHasSearched   bool
	actionSearchError         string
	actionSearchCategories    []string
	actionSearchStates        []string
	actionSearchOptionsLoaded bool
	todayTodos                []store.SourceboxActionSummary
	todayHistoryRecords       []store.SourceboxActionSummary
	todayRecommendedActions   []store.SourceboxActionSummary
	todayDataDate             string
	recommendedActionIDs      []string
	bookPageNumber            int
	bookSearchInput           string
	bookQuery                 string
	bookCategory              string
	bookSearchKey             string
	bookSearchLoaded          bool
	bookSearchPage            []store.SourceboxActionSummary
	bookSearchTotal           int
	bookSearchLoadedPage      int
	selectedBook              *store.SourceboxActionSummary
	bookDetailOpen            bool
	notes                     []store.SourceboxNote
	todos                     []store.SourceboxActionSummary
	timerRules                []store.SourceboxActionSummary
	habitActions              []store.SourceboxActionSummary
	habitQuery                string
	habitState                string
	habitSearchKey            string
	habitRecords              []store.SourceboxHabitRecord
	habitSearchError          string
	habitDialogOpen           bool
	habitDialogRecord         store.SourceboxHabitRecord
	habitDialogName           string
	habitDialogNote           string
	habitDialogCategory       string
	habitDialogQuestion       string
	habitDialogUnit           string
	habitDialogFrequencyNum   string
	habitDialogFrequencyDen   string
	habitDialogTargetValue    string
	habitDialogTargetType     string
	habitValueInputs          map[string]string
	habitStatsPeriod          string
	mainWindow                *mygo.Window
	appQuitting               bool
	todoTitle                 string
	todoRemark                string
	todoDialogOpen            bool
	clearDatabaseDialogOpen   bool
	todoDialogID              string
	todoDialogTitle           string
	todoDialogRemark          string
	todoDialogState           string
	todoDialogStart           string
	todoDialogEnd             string
	todoDialogCreated         string
	recordQuery               string
	recordStateFilter         string
	recordCategoryFilter      string
	recordFilterKey           string
	recordPageNumber          int
	recordSearchLoadedKey     string
	recordSearchLoadedPage    int
	recordSearchPage          []store.SourceboxActionSummary
	recordSearchTotal         int
	recordSearchError         string
	recordCategoryOptions     []string
	recordCategoriesLoaded    bool
	recordDialogOpen          bool
	recordDialogAction        store.SourceboxAction
	recordDialogName          string
	recordDialogRemark        string
	recordDialogCategory      string
	recordDialogLabels        string
	recordDialogRefs          string
	recordDialogStart         string
	recordDialogEnd           string
	recordDialogDuration      string
	recordDialogState         string
	recordDialogComments      []store.SourceboxActionComment
	recordDialogChecklists    []*store.SourceboxChecklist
	recordCommentInput        string
	recordCommentTab          int
	recordChecklistName       string
	recordChecklistLast       string
	timerName                 string
	timerWorkInput            string
	timerBreakInput           string
	timerWorkMinutes          int
	timerBreakMinutes         int
	timerRuleID               string
	timerRuleSelection        string
	timerRunning              bool
	timerPaused               bool
	timerWorkPhase            bool
	timerBreakCompleted       bool
	timerRemaining            time.Duration
	timerDeadline             time.Time
	timerPhaseStarted         time.Time
	timerElapsed              time.Duration
	timerStop                 chan struct{}
	timerGeneration           uint64
	timerCycles               int
	timerSaving               bool
	timerDailyStats           []store.SourceboxTimerDailyStatistic
	timerDailyStatsRuleID     string
	timerDailyStatsLoaded     bool
	timerDailyStatsError      string
	restOverlay               *mygo.Window
}

func NewWorkspace(services *service.Services) *Workspace {
	w := &Workspace{
		services:                services,
		page:                    "today",
		backend:                 services.BackendURL(),
		timerName:               "专注",
		timerWorkInput:          "40",
		timerBreakInput:         "5",
		timerWorkMinutes:        40,
		timerBreakMinutes:       5,
		timerWorkPhase:          true,
		timerRemaining:          40 * time.Minute,
		recordPageNumber:        1,
		bookPageNumber:          1,
		cliToolIDs:              service.KnownCLIToolIDs(),
		cliToolArguments:        make(map[string][]service.CLIToolArgument),
		cliToolArgumentsLoaded:  make(map[string]bool),
		cliToolArgumentsLoading: make(map[string]bool),
		cliToolArgumentsError:   make(map[string]string),
		cliToolValues:           make(map[string]map[string]*string),
		clipboardSelected:       -1,
	}
	w.refresh()
	w.loadTimerPreferences()
	for _, action := range w.timerRules {
		if workMinutes, breakMinutes, ok := parseTimerRule(action.Remark); ok {
			w.timerRuleID = action.ID
			w.timerName = action.Name
			w.timerWorkMinutes, w.timerBreakMinutes = workMinutes, breakMinutes
			w.timerWorkInput, w.timerBreakInput = strconv.Itoa(workMinutes), strconv.Itoa(breakMinutes)
			w.timerRemaining = time.Duration(workMinutes) * time.Minute
			break
		}
	}
	return w
}

func (w *Workspace) SetMainWindow(window *mygo.Window) {
	w.mainWindow = window
	w.windowTitle = w.pageTitle()
	window.SetTitle(w.windowTitle)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		w.appQuitting = true
	})
	mygo.App.OnQuitCanceled(func() {
		w.appQuitting = false
	})
	window.OnClose(func(event *mygo.CloseEvent) {
		if w.appQuitting {
			return
		}
		event.PreventDefault()
		window.Hide()
	})
	window.OnClosed(func() {
		if w.cliTerminal != nil {
			if err := w.cliTerminal.Close(); err != nil {
				log.Printf("close embedded CLI terminal: %v", err)
			}
		}
		if w.commandTerminal != nil {
			if err := w.commandTerminal.Close(); err != nil {
				log.Printf("close command management terminal: %v", err)
			}
		}
	})
	w.syncOnStartup()
}

func (w *Workspace) SetClipboardManager(manager *ClipboardManager) {
	w.clipboardManager = manager
	w.syncPomodoroTray()
}

func (w *Workspace) SetClipboardEntries(entries []store.ClipboardEntry) {
	w.clipboardEntries = entries
}

func (w *Workspace) SetMessage(message string) {
	w.message = message
}

func persistentModal(c *ui.Context, open *bool, fn func()) {
	if ui.Modal(c, open, fn).Dismissed() {
		*open = true
	}
}

func (w *Workspace) View(c *ui.Context) {
	title := w.pageTitle()
	if w.mainWindow != nil && title != w.windowTitle {
		w.windowTitle = title
		w.mainWindow.SetTitle(title)
	}
	ui.Row(c).Fill().Children(func() {
		ui.Sidebar(c, &w.page, func() {
			ui.SidebarSection(c, "工作空间", nil, func() {
				ui.SidebarItem(c, "today", nil, "今日")
				ui.SidebarItem(c, "todos", nil, "待办")
				ui.SidebarItem(c, "habits", nil, "习惯")
				ui.SidebarItem(c, "tasks", nil, "任务")
				ui.SidebarItem(c, "timer", nil, "番茄钟")
				ui.SidebarItem(c, "books", nil, "书籍")
				ui.SidebarItem(c, "commands", nil, "命令管理")
				ui.SidebarItem(c, "clipboard", nil, "剪贴板")
				ui.SidebarItem(c, "text-editor", nil, "文本编辑")
				ui.SidebarItem(c, "action-search", nil, "搜索")
			})
			ui.SidebarSection(c, "命令行工具", nil, func() {
				for _, toolID := range w.cliToolIDs {
					ui.SidebarItem(c, cliToolPageID(toolID), nil, toolID)
				}
			})
			ui.SidebarSection(c, "更多", nil, func() {
				ui.SidebarItem(c, "settings", nil, "设置")
			})
		}).Width(230).FillHeight()

		ui.Column(c).Fill().Padding(28).Gap(16).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, title).FontSize(24).Bold()
			})
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).FillWidth().Gap(16).Children(func() {
					switch w.page {
					case "action-search":
						w.actionSearchPage(c)
					case "today":
						w.today(c)
					case "timer":
						w.timerPage(c)
					case "tasks":
						w.recordPage(c)
					case "books":
						w.booksPage(c)
					case "commands":
						w.commandsPage(c)
					case "clipboard":
						w.clipboardPage(c)
					case "text-editor":
						w.textEditorPage(c)
					case "todos", "habits", "notes", "server-tools":
						w.module(c)
					case "settings":
						w.settingsPage(c)
					default:
						if toolID, ok := cliToolIDFromPage(w.page); ok {
							w.cliToolPage(c, toolID)
						} else {
							w.page = "today"
							w.today(c)
						}
					}
				})
			})
		})
	})
	if w.shouldShowErrorToast() {
		c.AddToast(ui.Toast{
			ID:    "workspace-error",
			Title: "操作失败", Description: w.message, Type: "error",
		})
	}
	persistentModal(c, &w.todoDialogOpen, func() {
		ui.Column(c).Width(560).Padding(24).Gap(14).
			Background(ui.RGB(255, 255, 255)).Radius(12).Children(func() {
			ui.Text(c, "编辑待办").FontSize(20).Bold()
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "标题").FontSize(13).Bold()
				ui.TextInput(c, &w.todoDialogTitle).FillWidth()
			})
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "备注").FontSize(13).Bold()
				ui.TextArea(c, &w.todoDialogRemark).Height(100).FillWidth()
			})
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "任务状态").FontSize(13).Bold()
				ui.Select(c, &w.todoDialogState, []string{"待办", "进行中", "已完成", "已取消"}).FillWidth()
			})
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "开始时间").FontSize(13).Bold()
				ui.TextInput(c, &w.todoDialogStart).Placeholder("YYYY-MM-DD HH:MM:SS").FillWidth()
			})
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "结束时间").FontSize(13).Bold()
				ui.Text(c, displayOptionalTime(w.todoDialogEnd)).FontSize(13)
			})
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "创建时间").FontSize(13).Bold()
				ui.Text(c, displayOptionalTime(w.todoDialogCreated)).FontSize(13)
			})
			ui.Row(c).Gap(10).Children(func() {
				if ui.PrimaryButton(c, "保存修改").Clicked() {
					state, ok := todoStateCode(w.todoDialogState)
					if !ok {
						w.message = "请选择有效的任务状态。"
						return
					}
					if err := w.services.UpdateTodo(
						w.todoDialogID, w.todoDialogTitle, w.todoDialogRemark, state, w.todoDialogStart,
					); err != nil {
						w.message = "更新待办失败：" + err.Error()
						return
					}
					w.todoDialogOpen = false
					w.refresh()
					w.message = "待办已更新；前往设置同步到服务端。"
					w.syncAfterSave("待办")
				}
				w.recommendationButton(c, w.todoDialogID)
				if ui.Button(c, "取消").Clicked() {
					w.todoDialogOpen = false
				}
			})
		})
	})
	persistentModal(c, &w.clearDatabaseDialogOpen, func() {
		ui.Column(c).Width(500).Padding(24).Gap(14).
			Background(ui.RGB(255, 255, 255)).Radius(12).Children(func() {
			ui.Text(c, "清空本地数据库？").FontSize(20).Bold()
			ui.Text(
				c,
				"此操作将永久删除本地同步数据、待同步变更、命令历史和自定义命令。不会删除服务端数据、应用设置或内置命令。",
			).FontSize(13)
			ui.Row(c).Gap(10).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					w.clearDatabaseDialogOpen = false
				}
				if ui.PrimaryButton(c, "确认清空").Clicked() {
					w.clearDatabase()
				}
			})
		})
	})
	persistentModal(c, &w.clipboardEditOpen, func() {
		ui.Column(c).Width(640).Padding(24).Gap(14).
			Background(ui.RGB(255, 255, 255)).Radius(12).Children(func() {
			ui.Text(c, "编辑剪贴板内容").FontSize(20).Bold()
			ui.TextArea(c, &w.clipboardEditContent).Height(260).FillWidth()
			ui.Row(c).Gap(10).Children(func() {
				if ui.PrimaryButton(c, "保存").Clicked() {
					w.saveClipboardEdit()
				}
				if ui.Button(c, "取消").Clicked() {
					w.clipboardEditOpen = false
				}
			})
		})
	})
	persistentModal(c, &w.clipboardClearOpen, func() {
		ui.Column(c).Width(480).Padding(24).Gap(14).
			Background(ui.RGB(255, 255, 255)).Radius(12).Children(func() {
			ui.Text(c, "清除全部剪贴板历史？").FontSize(20).Bold()
			ui.Text(c, "此操作会删除本地保存的全部剪贴板条目，无法撤销。").FontSize(13)
			ui.Row(c).Gap(10).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					w.clipboardClearOpen = false
				}
				if ui.PrimaryButton(c, "清除全部").Clicked() {
					w.clearClipboardHistory()
				}
			})
		})
	})
	persistentModal(c, &w.recordDialogOpen, func() {
		ui.Column(c).Width(720).Background(ui.RGB(255, 255, 255)).Radius(12).Children(func() {
			ui.Scroll(c).Height(680).Children(func() {
				ui.Column(c).FillWidth().Padding(24).Gap(12).Children(func() {
					title := "编辑任务"
					if w.recordDialogAction.ID == "" {
						title = "添加任务"
					}
					ui.Text(c, title).FontSize(20).Bold()
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "任务名称").FontSize(13).Bold()
						ui.TextInput(c, &w.recordDialogName).FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "备注信息").FontSize(13).Bold()
						ui.TextArea(c, &w.recordDialogRemark).Height(90).FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "标签（逗号分隔）").FontSize(13).Bold()
						ui.TextInput(c, &w.recordDialogLabels).FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "分类").FontSize(13).Bold()
						ui.TextInput(c, &w.recordDialogCategory).FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "关联行动引用").FontSize(13).Bold()
						ui.TextInput(c, &w.recordDialogRefs).
							Placeholder("action:<ID>，多个引用以分号分隔").FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "任务状态").FontSize(13).Bold()
						ui.Select(c, &w.recordDialogState, []string{"待办", "进行中", "已完成", "已取消"}).FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "开始时间").FontSize(13).Bold()
						ui.TextInput(c, &w.recordDialogStart).Placeholder("YYYY-MM-DD HH:MM:SS").FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "结束时间").FontSize(13).Bold()
						ui.TextInput(c, &w.recordDialogEnd).Placeholder("可留空").FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "持续时长（小时）").FontSize(13).Bold()
						ui.TextInput(c, &w.recordDialogDuration).Placeholder("例如 1.5").FillWidth()
					})
					ui.Row(c).Gap(10).Children(func() {
						if ui.PrimaryButton(c, "保存信息").Clicked() {
							w.saveRecord()
						}
						w.recommendationButton(c, w.recordDialogAction.ID)
						if ui.Button(c, "取消").Clicked() {
							w.recordDialogOpen = false
						}
					})
					if w.recordDialogAction.ID != "" {
						w.recordDetails(c)
					}
				})
			})
		})
	})
	w.habitEditorModal(c)
	persistentModal(c, &w.commandDialogOpen, func() {
		ui.Column(c).Width(1120).Padding(22).Gap(14).
			Background(ui.RGB(255, 255, 255)).Radius(12).Children(func() {
			title := "编辑命令"
			if w.commandDialog.ID == nil {
				title = "添加命令"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Row(c).FillWidth().Gap(16).Children(func() {
				ui.Column(c).Width(440).Gap(10).Children(func() {
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "命令内容").FontSize(13).Bold()
						ui.TextArea(c, &w.commandDialogCommand).Height(180).FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "别名").FontSize(13).Bold()
						ui.TextInput(c, &w.commandDialogAlias).Placeholder("@alias").FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "标签（逗号分隔）").FontSize(13).Bold()
						ui.TextInput(c, &w.commandDialogTags).Placeholder("#标签, #另一个").FillWidth()
					})
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, "备注").FontSize(13).Bold()
						ui.TextArea(c, &w.commandDialogRemark).Height(100).FillWidth()
					})
					ui.Row(c).Gap(10).Children(func() {
						runLabel := "执行"
						if w.commandTerminalRunning {
							runLabel = "执行中…"
						}
						if ui.PrimaryButton(c, runLabel).Disabled(w.commandTerminalRunning).Clicked() {
							w.runSourceboxCommand()
						}
						if ui.Button(c, "保存").Clicked() {
							w.saveSourceboxCommand()
						}
						w.commandRecommendationButton(c, w.commandDialog.ID)
						w.commandAliasButton(c)
						if ui.Button(c, "取消").Clicked() {
							w.closeCommandEditor()
						}
					})
				})
				ui.Column(c).Grow(1).MinWidth(0).Padding(12).Gap(10).
					Border(1, ui.RGB(210, 215, 225)).Radius(10).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, "执行终端").FontSize(16).Bold().Grow(1)
						if ui.Button(c, "Ctrl+C 终止").Disabled(!w.commandTerminalRunning).Clicked() {
							if w.commandTerminal != nil {
								w.commandTerminal.Send([]byte{3})
							}
						}
					})
					if w.commandTerminalStatus != "" {
						ui.Text(c, w.commandTerminalStatus).FontSize(12)
					}
					if w.commandTerminal != nil {
						terminal.View(c, w.commandTerminal).FillWidth().Height(540)
					} else {
						ui.Column(c).FillWidth().Height(540).Center().Children(func() {
							ui.Text(c, "点击“执行”后在此运行命令。").FontSize(13)
						})
					}
				})
			})
		})
	})
	persistentModal(c, &w.bookDetailOpen, func() {
		w.bookDetailDialog(c)
	})
}

func (w *Workspace) shouldShowErrorToast() bool {
	if !isErrorMessage(w.message) {
		w.lastErrorToast = ""
		return false
	}
	if w.message == w.lastErrorToast {
		return false
	}
	w.lastErrorToast = w.message
	return true
}

func (w *Workspace) pageTitle() string {
	if toolID, ok := cliToolIDFromPage(w.page); ok {
		return toolID
	}
	switch w.page {
	case "today":
		return "今日"
	case "action-search":
		return "搜索"
	case "todos":
		return "待办"
	case "habits":
		return "习惯"
	case "tasks":
		return "任务"
	case "books":
		return "书籍记录"
	case "commands":
		return "命令管理"
	case "clipboard":
		return "剪贴板管理"
	case "text-editor":
		return "文本编辑"
	case "timer":
		return "番茄钟"
	case "notes":
		return "便笺"
	case "settings":
		return "设置"
	default:
		return "今日 · 概览"
	}
}

func (w *Workspace) timerPage(c *ui.Context) {
	w.loadTimerDailyStatistics()
	w.panel(c, "番茄钟规则", "在下方设置桌面计时", func() {
		options := make([]string, 0, len(w.timerRules))
		rulesByOption := make(map[string]store.SourceboxActionSummary, len(w.timerRules))
		optionByRuleID := make(map[string]string, len(w.timerRules))
		for _, action := range w.timerRules {
			workMinutes, breakMinutes, ok := parseTimerRule(action.Remark)
			if !ok {
				continue
			}
			baseLabel := fmt.Sprintf("%s（专注 %d 分钟 · 休息 %d 分钟）", action.Name, workMinutes, breakMinutes)
			label := baseLabel
			for suffix := 2; ; suffix++ {
				if _, exists := rulesByOption[label]; !exists {
					break
				}
				label = fmt.Sprintf("%s #%d", baseLabel, suffix)
			}
			options = append(options, label)
			rulesByOption[label] = action
			optionByRuleID[action.ID] = label
		}
		if _, selected := rulesByOption[w.timerRuleSelection]; !selected {
			w.timerRuleSelection = optionByRuleID[w.timerRuleID]
		}
		if len(options) == 0 {
			ui.Text(c, "暂无可用的计时规则").FontSize(13)
		} else if ui.Select(c, &w.timerRuleSelection, options).Width(360).Changed() {
			action, selected := rulesByOption[w.timerRuleSelection]
			if !selected {
				return
			}
			if w.timerRunning || w.timerPaused {
				w.timerRuleSelection = optionByRuleID[w.timerRuleID]
				w.message = "当前计时正在进行，结束或重置后再切换规则。"
				return
			}
			workMinutes, breakMinutes, ok := parseTimerRule(action.Remark)
			if !ok {
				return
			}
			w.timerRuleID, w.timerName = action.ID, action.Name
			w.timerWorkMinutes, w.timerBreakMinutes = workMinutes, breakMinutes
			w.timerWorkInput, w.timerBreakInput = strconv.Itoa(workMinutes), strconv.Itoa(breakMinutes)
			w.timerRemaining = time.Duration(workMinutes) * time.Minute
			w.syncPomodoroTray()
			w.message = "已选择计时规则：" + action.Name
		}
	})
	w.panel(c, "计时器", "", func() {
		ui.Column(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &w.timerName).Label("规则名称").Width(360).Disabled(w.timerRunning || w.timerPaused || w.timerSaving)
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c, &w.timerWorkInput).Label("专注（分钟）").Width(174).
					Disabled(w.timerRunning || w.timerPaused || w.timerSaving)
				ui.TextInput(c, &w.timerBreakInput).Label("休息（分钟）").Width(174).
					Disabled(w.timerRunning || w.timerPaused || w.timerSaving)
			})
			phase := "准备专注"
			if w.timerPaused {
				if w.timerWorkPhase {
					phase = "专注已暂停"
				} else {
					phase = "休息已暂停"
				}
			} else if w.timerRunning {
				if w.timerWorkPhase {
					phase = "专注中"
				} else {
					phase = "休息中"
				}
			}
			ui.Text(c, phase).FontSize(16).Bold()
			ui.Text(c, formatTimerRemaining(w.timerRemaining)).FontSize(48).Bold()
			ui.Text(c, fmt.Sprintf("已完成 %d 个周期", w.timerCycles)).FontSize(13)
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				startLabel := "开始"
				if w.timerRunning {
					startLabel = "暂停"
				} else if w.timerPaused {
					startLabel = "继续"
				}
				if w.timerRunning && !w.timerWorkPhase {
					ui.Text(c, "休息中")
				} else {
					if ui.PrimaryButton(c, startLabel).Clicked() {
						if w.timerRunning {
							w.pausePomodoro()
						} else {
							w.startPomodoro()
						}
					}
				}
				if ui.Button(c, "重置").Clicked() {
					w.resetPomodoro()
				}
				if !w.timerRunning && !w.timerPaused && !w.timerSaving {
					if ui.Button(c, "保存规则").Clicked() {
						w.saveTimerRule(false)
					}
				}
			})
			if w.timerSaving {
				ui.Text(c, "正在保存计时规则…").FontSize(12)
			}
		})
	})
	w.panel(c, "每日统计", "", func() {
		if w.timerDailyStatsError != "" {
			ui.Text(c, w.timerDailyStatsError).FontSize(13)
			return
		}
		if len(w.timerDailyStats) == 0 {
			ui.Text(c, "暂无记录").FontSize(13)
			return
		}
		for _, statistic := range w.timerDailyStats {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, statistic.Date).Grow(1)
				ui.Text(c, "专注 "+formatTimerMinutes(statistic.WorkMinutes)+
					" · 休息 "+formatTimerMinutes(statistic.BreakMinutes)).FontSize(12)
			})
		}
	})
}

func (w *Workspace) loadTimerDailyStatistics() {
	if w.timerDailyStatsLoaded && w.timerDailyStatsRuleID == w.timerRuleID {
		return
	}
	w.timerDailyStatsLoaded = true
	w.timerDailyStatsRuleID = w.timerRuleID
	w.timerDailyStats = nil
	w.timerDailyStatsError = ""
	if w.timerRuleID == "" {
		return
	}
	statistics, err := w.services.TimerDailyStatistics(w.timerRuleID)
	if err != nil {
		w.timerDailyStatsError = "读取计时统计失败：" + err.Error()
		return
	}
	w.timerDailyStats = statistics
}

func (w *Workspace) today(c *ui.Context) {
	today := time.Now().Format("2006-01-02")
	if today != w.todayDataDate {
		if err := w.loadTodayData(today); err != nil {
			w.message = "读取今日数据失败：" + err.Error()
			w.todayDataDate = today
		}
	}
	actions := mergeActionGroups(w.todayTodos, w.todayHistoryRecords, w.todayRecommendedActions)
	w.showActionList(c, "今日数据", "", actions, true)
}

func (w *Workspace) loadTodayData(date string) error {
	todos, _, err := w.services.SearchSourceboxActions(store.SourceboxActionSearchFilters{
		Type: "todo", StartFrom: date, StartTo: date,
	}, 0, 0)
	if err != nil {
		return err
	}
	history, _, err := w.services.SearchSourceboxActions(store.SourceboxActionSearchFilters{
		Type: "record", State: "doing", RandomOrder: true,
	}, 10, 0)
	if err != nil {
		return err
	}
	recommended, _, err := w.services.SearchSourceboxActions(store.SourceboxActionSearchFilters{
		RecommendedTable: "action_record",
	}, 0, 0)
	if err != nil {
		return err
	}
	w.todayTodos = todos
	w.todayHistoryRecords = history
	w.todayRecommendedActions = recommended
	w.todayDataDate = date
	return nil
}

func mergeActionGroups(groups ...[]store.SourceboxActionSummary) []store.SourceboxActionSummary {
	actions := make([]store.SourceboxActionSummary, 0)
	seen := make(map[string]struct{})
	for _, group := range groups {
		for _, action := range group {
			if _, ok := seen[action.ID]; ok {
				continue
			}
			seen[action.ID] = struct{}{}
			actions = append(actions, action)
		}
	}
	sort.SliceStable(actions, func(i, j int) bool {
		return actions[i].Start > actions[j].Start
	})
	return actions
}

func (w *Workspace) booksPage(c *ui.Context) {
	const pageSize = 15
	searchKey := w.bookQuery + "\x00" + w.bookCategory
	if !w.bookSearchLoaded || searchKey != w.bookSearchKey || w.bookPageNumber != w.bookSearchLoadedPage {
		w.bookSearchKey = searchKey
		w.bookSearchLoadedPage = w.bookPageNumber
		w.bookSearchLoaded = true
		results, total, err := w.services.SearchSourceboxActions(store.SourceboxActionSearchFilters{
			Type: "book", Category: w.bookCategory, Query: w.bookQuery, SortField: "start",
			SortFallbackToCreateTime: true,
		}, pageSize, (w.bookPageNumber-1)*pageSize)
		if err != nil {
			w.bookSearchPage = nil
			w.bookSearchTotal = 0
			w.message = "搜索书籍记录失败：" + err.Error()
		} else {
			w.bookSearchPage = results
			w.bookSearchTotal = total
		}
	}
	pageCount := (w.bookSearchTotal + pageSize - 1) / pageSize
	if pageCount == 0 {
		pageCount = 1
	}
	if w.bookPageNumber > pageCount {
		w.bookPageNumber = pageCount
	}
	pageBooks := w.bookSearchPage

	w.panel(c, "搜索与分类", "", func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &w.bookSearchInput).Placeholder("输入书名").FillWidth()
			if ui.PrimaryButton(c, "搜索").Clicked() {
				w.bookQuery = strings.TrimSpace(w.bookSearchInput)
				w.bookPageNumber = 1
			}
			if ui.Button(c, "清除").Clicked() {
				w.bookSearchInput = ""
				w.bookQuery = ""
				w.bookPageNumber = 1
			}
			if ui.Button(c, "刷新").Clicked() {
				w.refresh()
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "类别").FontSize(12)
			for _, option := range []struct {
				value string
				label string
			}{
				{value: "", label: "全部"},
				{value: "ebook", label: "电子书"},
				{value: "comic", label: "漫画"},
			} {
				option := option
				if option.value == w.bookCategory {
					if ui.PrimaryButton(c, option.label).Clicked() {
						w.bookCategory = option.value
						w.bookPageNumber = 1
					}
				} else if ui.Button(c, option.label).Clicked() {
					w.bookCategory = option.value
					w.bookPageNumber = 1
				}
			}
		})
	})

	w.panel(c, "书籍记录", "", func() {
		if w.bookSearchTotal == 0 && w.bookQuery == "" && w.bookCategory == "" {
			ui.Text(c, "还没有书籍记录。").FontSize(13)
			return
		}
		if w.bookSearchTotal == 0 {
			ui.Text(c, "没有匹配的书籍。").FontSize(13)
			return
		}
		for _, record := range pageBooks {
			book := record
			ui.Column(c).FillWidth().Padding(12).Gap(6).
				Border(1, ui.RGB(225, 228, 235)).Radius(8).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, book.Name).Bold().Grow(1)
					ui.Text(c, bookCategoryLabel(book.Category)).FontSize(12)
				})
				for _, detail := range strings.Split(book.Remark, ";") {
					if detail = strings.TrimSpace(detail); detail != "" {
						ui.Text(c, detail).FontSize(12)
					}
				}
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					if book.Labels != "" {
						ui.Text(c, "type: "+book.Labels).FontSize(11).Grow(1)
					} else {
						ui.Text(c, "").Grow(1)
					}
					if book.Device != "" {
						ui.Text(c, "device: "+book.Device).FontSize(11)
					}
					if ui.Button(c, "查看详情").Clicked() {
						w.selectedBook = &book
						w.bookDetailOpen = true
					}
				})
			})
		}
	})

	w.panel(c, "分页", "", func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "上一页").Clicked() && w.bookPageNumber > 1 {
				w.bookPageNumber--
			}
			ui.Text(c, fmt.Sprintf("第 %d 页 · %d 条", w.bookPageNumber, len(pageBooks))).Grow(1)
			if ui.Button(c, "下一页").Clicked() && w.bookPageNumber < pageCount {
				w.bookPageNumber++
			}
		})
	})
}

func (w *Workspace) bookDetailDialog(c *ui.Context) {
	if w.selectedBook == nil {
		ui.Text(c, "未选择书籍记录。").FontSize(13)
		return
	}
	book := *w.selectedBook
	ui.Column(c).Width(720).Background(ui.RGB(255, 255, 255)).Radius(12).Children(func() {
		ui.Scroll(c).Height(680).Children(func() {
			ui.Column(c).FillWidth().Padding(24).Gap(12).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "书籍详情").FontSize(20).Bold().Grow(1)
					if ui.Button(c, "关闭").Clicked() {
						w.bookDetailOpen = false
						w.selectedBook = nil
					}
				})
				ui.Text(c, book.Name).FontSize(22).Bold()
				ui.Text(c, bookCategoryLabel(book.Category)).FontSize(14)
				for _, detail := range strings.Split(book.Remark, ";") {
					if detail = strings.TrimSpace(detail); detail != "" {
						ui.Text(c, detail).FontSize(14)
					}
				}
				if book.Device != "" {
					ui.Text(c, "设备："+book.Device).FontSize(13)
				}
				if book.Labels != "" {
					ui.Text(c, "标签："+book.Labels).FontSize(13)
				}
				if book.Start != "" {
					ui.Text(c, "开始："+book.Start).FontSize(13)
				}
				if book.End != "" {
					ui.Text(c, "结束："+book.End).FontSize(13)
				}
				if book.CreateTime != "" {
					ui.Text(c, "创建时间："+book.CreateTime).FontSize(13)
				}
			})
		})
	})
}

func bookCategoryLabel(category string) string {
	if category == "comic" {
		return "漫画"
	}
	return "电子书"
}

func (w *Workspace) clipboardPage(c *ui.Context) {
	w.panel(c, "剪贴板历史", "自动保存复制的文本，最多保留最近 50 条。双击条目可复制回系统剪贴板。", func() {
		if len(w.clipboardEntries) == 0 {
			ui.Text(c, "暂无剪贴板历史。").FontSize(13)
			return
		}
		w.clipboardList.Key = func(index int) any { return w.clipboardEntries[index].ID }
		w.clipboardList.Selected = &w.clipboardSelected
		w.clipboardList.Label = func(index int) string {
			return w.clipboardEntries[index].Content
		}
		ui.List(c, &w.clipboardList, len(w.clipboardEntries), func(index int) {
			entry := w.clipboardEntries[index]
			row := ui.Row(c).FillWidth().Gap(12).Padding(12).
				Border(1, ui.RGB(225, 228, 235)).Radius(8).Children(func() {
				ui.Column(c).Grow(1).Gap(5).Children(func() {
					ui.Text(c, formatClipboardTime(entry.CopiedAt)).FontSize(11)
					ui.Text(c, entry.Content).FontSize(13)
				})
				if ui.Button(c, "编辑").Clicked() {
					w.clipboardEditID = entry.ID
					w.clipboardEditContent = entry.Content
					w.clipboardEditOpen = true
				}
				if ui.Button(c, "删除").Clicked() {
					w.deleteClipboardEntry(entry.ID)
				}
			})
			if row.RowDoubleClicked() {
				w.copyClipboardEntry(entry.Content)
			}
		}).FillWidth().Height(560)
	})
	ui.Row(c).FillWidth().Children(func() {
		ui.Text(c, "").Grow(1)
		if ui.Button(c, "清除历史").Clicked() {
			w.clipboardClearOpen = true
		}
	})
}

func formatClipboardTime(value string) string {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return value
	}
	return parsed.Local().Format("2006-01-02 15:04:05")
}

func (w *Workspace) copyClipboardEntry(content string) {
	if w.clipboardManager != nil {
		w.clipboardManager.copy(content)
		return
	}
	if err := mygo.Clipboard.Write(transfer.TextData(content)); err != nil {
		w.SetMessage("剪贴板写入失败：" + err.Error())
	}
}

func (w *Workspace) saveClipboardEdit() {
	var err error
	if w.clipboardManager != nil {
		err = w.clipboardManager.UpdateEntry(w.clipboardEditID, w.clipboardEditContent)
	} else {
		_, err = w.services.UpdateClipboardEntry(w.clipboardEditID, w.clipboardEditContent)
		if err == nil {
			entries, listErr := w.services.ListClipboardEntries()
			if listErr != nil {
				err = listErr
			} else {
				w.SetClipboardEntries(entries)
			}
		}
	}
	if err != nil {
		w.message = "编辑剪贴板内容失败：" + err.Error()
		return
	}
	w.clipboardEditOpen = false
	w.message = "剪贴板内容已更新。"
}

func (w *Workspace) deleteClipboardEntry(id string) {
	var err error
	if w.clipboardManager != nil {
		err = w.clipboardManager.DeleteEntry(id)
	} else {
		err = w.services.DeleteClipboardEntry(id)
		if err == nil {
			entries, listErr := w.services.ListClipboardEntries()
			if listErr != nil {
				err = listErr
			} else {
				w.SetClipboardEntries(entries)
			}
		}
	}
	if err != nil {
		w.message = "删除剪贴板条目失败：" + err.Error()
		return
	}
	w.message = "剪贴板条目已删除。"
}

func (w *Workspace) clearClipboardHistory() {
	var err error
	if w.clipboardManager != nil {
		err = w.clipboardManager.ClearHistory()
	} else {
		err = w.services.ClearClipboardHistory()
		if err == nil {
			w.SetClipboardEntries(nil)
		}
	}
	if err != nil {
		w.message = "清除剪贴板历史失败：" + err.Error()
	} else {
		w.message = "剪贴板历史已清除。"
	}
	w.clipboardClearOpen = false
}

func (w *Workspace) module(c *ui.Context) {
	if w.page == "todos" {
		w.todoPage(c)
		return
	}
	var description string
	switch w.page {
	case "habits":
		description = "追踪每日习惯，查看近期完成情况并管理习惯目标。"
	case "notes":
		description = "查看便笺。"
	}
	ui.Text(c, description).FontSize(14)
	switch w.page {
	case "habits":
		w.habitPage(c)
	case "notes":
		w.panel(c, "便笺列表", "", func() {
			if len(w.notes) == 0 {
				ui.Text(c, "暂无便笺记录。").FontSize(13)
			}
			for _, note := range w.notes {
				ui.Column(c).FillWidth().Padding(12).Gap(6).
					Border(1, ui.RGB(225, 228, 235)).Radius(8).Children(func() {
					ui.Text(c, note.Content).FontSize(14)
					date := ""
					if note.Date != nil {
						date = *note.Date
					}
					ui.Text(c, date).FontSize(11)
				})
			}
		})
	}
}

func (w *Workspace) cliToolPage(c *ui.Context, id string) {
	if !hasCLITool(w.cliToolIDs, id) {
		w.panel(c, "CLI 工具", "此工具不在桌面端支持列表中。", func() {
			ui.Text(c, id).FontSize(12)
		})
		return
	}
	if !w.cliToolArgumentsLoaded[id] {
		if !w.cliToolArgumentsLoading[id] && w.cliToolArgumentsError[id] == "" {
			w.loadCLIToolArguments(id)
		}
		w.panel(c, id, "", func() {
			if w.cliToolArgumentsLoading[id] {
				ui.Text(c, "正在读取工具参数…").FontSize(12)
			} else if message := w.cliToolArgumentsError[id]; message != "" {
				ui.Text(c, message).FontSize(12)
				if ui.Button(c, "重新读取参数").Clicked() {
					delete(w.cliToolArgumentsError, id)
					w.loadCLIToolArguments(id)
				}
			}
		})
		return
	}

	tool := service.CLITool{ID: id, Arguments: w.cliToolArguments[id]}
	w.ensureCLIToolValues(tool)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1)
		label := "执行命令"
		if w.cliToolRunning {
			label = "执行中…"
		}
		if ui.PrimaryButton(c, label).Disabled(w.cliToolRunning).Clicked() {
			w.executeCLITool(tool)
		}
	})

	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(16).Children(func() {
		panel := func(title string, body func()) {
			ui.Column(c).Grow(1).MinWidth(0).Padding(16).Gap(10).
				Border(1, ui.RGB(210, 215, 225)).Radius(10).Children(func() {
				ui.Text(c, title).FontSize(16).Bold()
				body()
			})
		}
		panel("参数", func() {
			if len(tool.Arguments) == 0 {
				ui.Text(c, "此工具无需参数。").FontSize(13)
			}
			for _, argument := range tool.Arguments {
				value := w.cliToolValues[tool.ID][argument.Key]
				label := "--" + argument.Key
				if argument.Required {
					label += " *"
				}
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Text(c, label).FontSize(13).Bold()
					switch argument.FileType {
					case "file":
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							ui.TextInput(c, value).Placeholder(argument.Demo).Grow(1)
							if ui.Button(c, "选择文件").Clicked() {
								w.selectCLIToolPath(value, argument.FileType)
							}
						})
					case "folder":
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							ui.TextInput(c, value).Placeholder(argument.Demo).Grow(1)
							if ui.Button(c, "选择目录").Clicked() {
								w.selectCLIToolPath(value, argument.FileType)
							}
						})
					default:
						ui.TextInput(c, value).Placeholder(argument.Demo).FillWidth()
					}
					if argument.Description != "" {
						ui.Text(c, argument.Description).FontSize(11)
					}
				})
			}
		})
		panel("执行终端", func() {
			if w.cliToolTerminalID == tool.ID && w.cliToolOutput != "" {
				ui.Text(c, w.cliToolOutput).FontSize(12)
			}
			if w.cliTerminal != nil && w.cliToolTerminalID == tool.ID {
				terminal.View(c, w.cliTerminal).FillWidth().Height(560)
			} else {
				ui.Column(c).FillWidth().Height(560).Center().Children(func() {
					ui.Text(c, "点击右上角执行命令以查看终端输出。").FontSize(13)
				})
			}
		})
	})
}

func (w *Workspace) selectCLIToolPath(value *string, fileType string) {
	isFolder := fileType == "folder"
	title, itemType := "选择文件", "文件"
	if isFolder {
		title, itemType = "选择目录", "目录"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    w.mainWindow,
		Title:     title,
		Directory: isFolder,
		Multiple:  fileType == "file",
	})
	if err != nil {
		w.message = "选择" + itemType + "失败：" + err.Error()
		return
	}
	if len(paths) > 0 {
		*value = cliSelectedPathValue(paths)
	}
}

func cliSelectedPathValue(paths []string) string {
	return strings.Join(paths, ",")
}

func (w *Workspace) loadCLIToolArguments(toolID string) {
	if w.cliToolArgumentsLoading[toolID] || w.mainWindow == nil {
		return
	}
	w.cliToolArgumentsLoading[toolID] = true
	window := w.mainWindow
	go func() {
		arguments, err := w.services.CLIToolArguments(toolID)
		window.Update(func() {
			w.cliToolArgumentsLoading[toolID] = false
			if err != nil {
				w.cliToolArgumentsError[toolID] = "读取 CLI 工具参数失败：" + err.Error()
				return
			}
			w.cliToolArguments[toolID] = arguments
			w.cliToolArgumentsLoaded[toolID] = true
			delete(w.cliToolArgumentsError, toolID)
			w.ensureCLIToolValues(service.CLITool{ID: toolID, Arguments: arguments})
		})
	}()
}

func (w *Workspace) ensureCLIToolValues(tool service.CLITool) {
	if w.cliToolValues == nil {
		w.cliToolValues = make(map[string]map[string]*string)
	}
	values := w.cliToolValues[tool.ID]
	if values == nil {
		values = make(map[string]*string, len(tool.Arguments))
		w.cliToolValues[tool.ID] = values
	}
	for _, argument := range tool.Arguments {
		if values[argument.Key] == nil {
			value := argument.DefaultValue
			values[argument.Key] = &value
		}
	}
}

func (w *Workspace) cliToolValuesFor(tool service.CLITool) map[string]string {
	values := make(map[string]string, len(tool.Arguments))
	for _, argument := range tool.Arguments {
		if value := w.cliToolValues[tool.ID][argument.Key]; value != nil {
			values[argument.Key] = *value
		}
	}
	return values
}

func (w *Workspace) executeCLITool(tool service.CLITool) {
	if w.cliToolRunning {
		return
	}
	window := w.mainWindow
	if window == nil {
		w.cliToolOutput = "执行失败：主窗口尚未就绪。"
		return
	}
	values := w.cliToolValuesFor(tool)
	command, err := w.services.CLIToolCommand(tool, values)
	if err != nil {
		w.cliToolTerminalID = tool.ID
		w.cliToolOutput = "执行失败：" + err.Error()
		return
	}
	workingDir, err := os.Getwd()
	if err != nil {
		w.cliToolTerminalID = tool.ID
		w.cliToolOutput = "获取命令工作目录失败：" + err.Error()
		return
	}
	if w.cliTerminal != nil {
		if err := w.cliTerminal.Close(); err != nil {
			w.cliToolTerminalID = tool.ID
			w.cliToolOutput = "关闭上次执行终端失败：" + err.Error()
			return
		}
		w.cliTerminal = nil
	}
	w.cliToolRunID++
	runID := w.cliToolRunID
	w.cliToolTerminalID = tool.ID
	w.cliToolRunning = true
	w.cliToolOutput = "正在执行…"
	term, err := terminal.New(terminal.Options{
		Command: command,
		Dir:     workingDir,
		OnExit: func(code int) {
			window.Update(func() {
				if w.cliToolRunID != runID {
					return
				}
				w.cliToolRunning = false
				w.cliToolOutput = fmt.Sprintf("执行结束，退出码：%d", code)
			})
		},
	})
	if err != nil {
		window.Update(func() {
			w.cliToolRunning = false
			w.cliToolOutput = "创建终端失败：" + err.Error()
		})
		return
	}
	w.cliTerminal = term
}

func (w *Workspace) commandsPage(c *ui.Context) {
	searchKey := strings.TrimSpace(w.commandQuery) + "\x00" + strconv.FormatBool(w.commandRecommendedOnly)
	if searchKey != w.commandSearchKey {
		w.commandSearchKey = searchKey
		commands, err := w.services.SearchSourceboxCommands(w.commandQuery, w.commandRecommendedOnly)
		if err != nil {
			w.commandSearchResults = nil
			w.commandSearchError = "搜索命令失败：" + err.Error()
		} else {
			w.commandSearchResults = commands
			w.commandSearchError = ""
		}
	}
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &w.commandQuery).Placeholder("搜索命令、别名、标签或备注").FillWidth()
		if w.commandRecommendedOnly {
			if ui.PrimaryButton(c, "推荐中").Clicked() {
				w.commandRecommendedOnly = false
			}
		} else if ui.Button(c, "推荐").Clicked() {
			w.commandRecommendedOnly = true
		}
		if ui.PrimaryButton(c, "添加命令").Clicked() {
			w.openCommandEditor(nil)
		}
	})
	w.panel(c, "命令", "按创建时间倒序", func() {
		if w.commandSearchError != "" {
			ui.Text(c, w.commandSearchError).FontSize(13)
			return
		}
		if len(w.commandSearchResults) == 0 {
			ui.Text(c, "没有匹配的命令。").FontSize(13)
			return
		}
		for _, command := range w.commandSearchResults {
			command := command
			card := ui.Column(c).FillWidth().Padding(12).Gap(6).
				Border(1, ui.RGB(225, 228, 235)).Radius(8)
			card.Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					if w.isRecommendedCommand(sourceboxString(command.ID)) {
						ui.Text(c, "★").FontSize(15)
					}
					ui.Text(c, command.Cmd).Bold().Grow(1)
					if ui.Button(c, "编辑").Clicked() {
						w.openCommandEditor(&command)
					}
				})
				ui.Row(c).FillWidth().Gap(12).Children(func() {
					if alias := sourceboxString(command.Alias); alias != "" {
						ui.Text(c, alias).FontSize(12)
					}
					if len(command.Tags) != 0 {
						ui.Text(c, strings.Join(command.Tags, " ")).FontSize(12)
					}
				})
				if remark := sourceboxString(command.Remark); remark != "" {
					ui.Text(c, remark).FontSize(12)
				}
			})
			if card.Clicked() {
				w.openCommandEditor(&command)
			}
		}
	})
}

func (w *Workspace) openCommandEditor(command *store.SourceboxCommand) {
	if command == nil {
		w.commandDialog = store.SourceboxCommand{}
		w.commandDialogCommand = ""
		w.commandDialogAlias = ""
		w.commandAliasStored = false
		w.commandAliasStateError = ""
		w.commandDialogTags = ""
		w.commandDialogRemark = ""
	} else {
		w.commandDialog = *command
		w.commandDialogCommand = command.Cmd
		w.commandDialogAlias = sourceboxString(command.Alias)
		w.commandDialogTags = strings.Join(command.Tags, ", ")
		w.commandDialogRemark = sourceboxString(command.Remark)
		w.refreshCommandAliasState()
	}
	w.commandTerminalStatus = ""
	w.commandDialogOpen = true
}

func (w *Workspace) saveSourceboxCommand() {
	alias := strings.TrimSpace(w.commandDialogAlias)
	remark := strings.TrimSpace(w.commandDialogRemark)
	var aliasValue, remarkValue *string
	if alias != "" {
		aliasValue = &alias
	}
	if remark != "" {
		remarkValue = &remark
	}
	tags := make([]string, 0)
	for _, tag := range strings.Split(w.commandDialogTags, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	command := w.commandDialog
	command.Cmd = strings.TrimSpace(w.commandDialogCommand)
	command.Alias = aliasValue
	command.Tags = tags
	command.Remark = remarkValue
	saved, err := w.services.SaveSourceboxCommand(command)
	if err != nil {
		w.message = "保存服务器命令失败：" + err.Error()
		return
	}
	w.commandDialog = saved
	w.commandDialogCommand = saved.Cmd
	w.commandDialogAlias = sourceboxString(saved.Alias)
	w.commandDialogTags = strings.Join(saved.Tags, ", ")
	w.commandDialogRemark = sourceboxString(saved.Remark)
	w.commandSearchKey = ""
	w.message = "服务器命令已保存。"
	w.refreshCommandAliasState()
	w.syncAfterSave("服务器命令")
}

func (w *Workspace) commandAliasButton(c *ui.Context) {
	alias := strings.TrimSpace(sourceboxString(w.commandDialog.Alias))
	commandID := strings.TrimSpace(sourceboxString(w.commandDialog.ID))
	aliasIsCurrent := strings.TrimSpace(w.commandDialogAlias) == alias &&
		strings.TrimSpace(w.commandDialogCommand) == strings.TrimSpace(w.commandDialog.Cmd)
	label := "设为别名"
	if w.commandAliasStored {
		label = "取消别名"
	}
	disabled := commandID == "" || alias == "" || !aliasIsCurrent || w.commandAliasStateError != ""
	if ui.Button(c, label).Disabled(disabled).Clicked() {
		var err error
		if w.commandAliasStored {
			err = w.services.RemoveSourceboxCommandAlias(alias, w.commandDialog.Cmd)
		} else {
			err = w.services.SetSourceboxCommandAlias(alias, w.commandDialog.Cmd)
		}
		if err != nil {
			w.message = "更新命令别名失败：" + err.Error()
			return
		}
		w.refreshCommandAliasState()
		if w.commandAliasStateError != "" {
			return
		}
		if w.commandAliasStored {
			w.message = "命令已设为别名。"
		} else {
			w.message = "命令别名已取消。"
		}
	}
}

func (w *Workspace) refreshCommandAliasState() {
	w.commandAliasStored = false
	w.commandAliasStateError = ""
	alias := strings.TrimSpace(sourceboxString(w.commandDialog.Alias))
	commandID := strings.TrimSpace(sourceboxString(w.commandDialog.ID))
	if alias == "" || commandID == "" {
		return
	}
	stored, err := w.services.SourceboxCommandAliasStored(alias, w.commandDialog.Cmd)
	if err != nil {
		w.commandAliasStateError = err.Error()
		w.message = "读取命令别名失败：" + err.Error()
		return
	}
	w.commandAliasStored = stored
}

func (w *Workspace) commandRecommendationButton(c *ui.Context, commandID *string) {
	id := strings.TrimSpace(sourceboxString(commandID))
	label := "☆ 推荐"
	disabled := false
	if id == "" {
		label = "保存后推荐"
		disabled = true
	} else if w.isRecommendedCommand(id) {
		label = "★ 已推荐"
		disabled = true
	}
	if ui.Button(c, label).Disabled(disabled).Clicked() {
		if err := w.services.SetSourceboxCommandRecommended(id, true); err != nil {
			w.message = "推荐命令失败：" + err.Error()
			return
		}
		recommendedIDs, err := w.services.ListRecommendedSourceboxCommandIDs()
		if err != nil {
			w.message = "读取推荐命令失败：" + err.Error()
			return
		}
		w.recommendedCommandIDs = recommendedIDs
		w.message = "命令已推荐。"
		w.syncAfterSave("命令推荐")
	}
}

func (w *Workspace) isRecommendedCommand(commandID string) bool {
	for _, recommendedID := range w.recommendedCommandIDs {
		if recommendedID == commandID {
			return true
		}
	}
	return false
}

func (w *Workspace) runSourceboxCommand() {
	command := strings.TrimSpace(w.commandDialogCommand)
	if command == "" {
		w.commandTerminalStatus = "请输入要执行的命令。"
		return
	}
	if w.commandTerminalRunning {
		return
	}
	window := w.mainWindow
	if window == nil {
		w.commandTerminalStatus = "执行失败：主窗口尚未就绪。"
		return
	}
	if w.commandTerminal != nil {
		if err := w.commandTerminal.Close(); err != nil {
			w.commandTerminalStatus = "关闭上次执行终端失败：" + err.Error()
			return
		}
		w.commandTerminal = nil
	}
	workingDir, err := os.Getwd()
	if err != nil {
		w.commandTerminalStatus = "获取命令工作目录失败：" + err.Error()
		return
	}
	w.commandTerminalRunID++
	runID := w.commandTerminalRunID
	w.commandTerminalRunning = true
	w.commandTerminalStatus = "正在执行…"
	term, err := terminal.New(terminal.Options{
		Command: commandShellArgs(command),
		Dir:     workingDir,
		OnExit: func(code int) {
			window.Update(func() {
				if w.commandTerminalRunID != runID {
					return
				}
				w.commandTerminalRunning = false
				w.commandTerminalStatus = fmt.Sprintf("执行结束，退出码：%d", code)
			})
		},
	})
	if err != nil {
		w.commandTerminalRunning = false
		w.commandTerminalStatus = "创建终端失败：" + err.Error()
		return
	}
	w.commandTerminal = term
}

func (w *Workspace) closeCommandEditor() {
	w.commandTerminalRunID++
	if w.commandTerminal != nil {
		if err := w.commandTerminal.Close(); err != nil {
			w.message = "关闭命令终端失败：" + err.Error()
		}
		w.commandTerminal = nil
	}
	w.commandTerminalRunning = false
	w.commandDialogOpen = false
}

func commandShellArgs(command string) []string {
	if runtime.GOOS == "windows" {
		shell := strings.TrimSpace(os.Getenv("COMSPEC"))
		if shell == "" {
			shell = "cmd.exe"
		}
		return []string{shell, "/D", "/S", "/C", command}
	}
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = "/bin/sh"
	}
	return []string{shell, "-lc", command}
}

func sourceboxString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func cliToolPageID(id string) string {
	return "cli-tool:" + id
}

func cliToolIDFromPage(page string) (string, bool) {
	id, ok := strings.CutPrefix(page, "cli-tool:")
	return id, ok && id != ""
}

func hasCLITool(toolIDs []string, id string) bool {
	for _, toolID := range toolIDs {
		if toolID == id {
			return true
		}
	}
	return false
}

func (w *Workspace) todoPage(c *ui.Context) {
	w.panel(c, "添加待办", "", func() {
		ui.TextInput(c, &w.todoTitle).Label("标题").FillWidth()
		ui.TextArea(c, &w.todoRemark).Label("备注").Height(90).FillWidth()
		if ui.PrimaryButton(c, "保存").Clicked() {
			if err := w.services.CreateTodo(w.todoTitle, w.todoRemark); err != nil {
				w.message = "保存待办失败：" + err.Error()
			} else {
				w.todoTitle, w.todoRemark = "", ""
				w.refresh()
				w.message = "待办已保存；前往设置同步到服务端。"
				w.syncAfterSave("待办")
			}
		}
	})
	w.panel(c, "待办列表", "", func() {
		if len(w.todos) == 0 {
			ui.Text(c, "暂无待办。").FontSize(13)
			return
		}
		for _, todo := range w.todos {
			ui.Column(c).FillWidth().Padding(12).Gap(6).
				Border(1, ui.RGB(225, 228, 235)).Radius(8).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					mark := "○"
					if todo.State == "done" {
						mark = "✓"
					}
					if ui.Button(c, mark).Clicked() {
						nextState := "done"
						if todo.State == "done" {
							nextState = "todo"
						}
						if err := w.services.SetTodoState(todo.ID, nextState); err != nil {
							w.message = "更新待办失败：" + err.Error()
						} else {
							w.refresh()
							w.message = "待办状态已更新；前往设置同步到服务端。"
							w.syncAfterSave("待办状态")
						}
					}
					details := ui.Column(c).Grow(1).Gap(3)
					details.Children(func() {
						ui.Text(c, todo.Name).Bold().FillWidth()
						if todo.Remark != "" {
							ui.Text(c, todo.Remark).FontSize(12)
						}
					})
					if details.Clicked() {
						w.openTodoEditor(todo.ID)
					}
					start := ui.Text(c, todo.Start).FontSize(12)
					if start.Clicked() {
						w.openTodoEditor(todo.ID)
					}
				})
			})
		}
	})
}

func (w *Workspace) recordPage(c *ui.Context) {
	if w.recordStateFilter == "" {
		w.recordStateFilter = "全部"
	}
	if w.recordCategoryFilter == "" {
		w.recordCategoryFilter = "全部"
	}
	if !w.recordCategoriesLoaded {
		categories, err := w.services.ListSourceboxActionSearchOptions("record", "category")
		w.recordCategoriesLoaded = true
		if err != nil {
			w.message = "读取任务分类失败：" + err.Error()
		} else {
			w.recordCategoryOptions = categories
		}
	}
	categoryOptions := append([]string{"全部"}, w.recordCategoryOptions...)

	filterKey := strings.ToLower(strings.TrimSpace(w.recordQuery)) + "\x00" +
		w.recordStateFilter + "\x00" + w.recordCategoryFilter
	if filterKey != w.recordFilterKey {
		w.recordFilterKey = filterKey
		w.recordPageNumber = 1
	}
	if filterKey != w.recordSearchLoadedKey || w.recordPageNumber != w.recordSearchLoadedPage {
		w.recordSearchLoadedKey = filterKey
		w.recordSearchLoadedPage = w.recordPageNumber
		state := ""
		if w.recordStateFilter != "全部" {
			state, _ = recordStateCode(w.recordStateFilter)
		}
		category := ""
		if w.recordCategoryFilter != "全部" {
			category = w.recordCategoryFilter
		}
		results, total, err := w.services.SearchSourceboxActions(store.SourceboxActionSearchFilters{
			Type: "record", State: state, Category: category, Query: w.recordQuery,
			SearchAllTextFields: true, SortField: "start", SortFallbackToCreateTime: true,
		}, 15, (w.recordPageNumber-1)*15)
		if err != nil {
			w.recordSearchPage = nil
			w.recordSearchTotal = 0
			w.recordSearchError = "搜索任务失败：" + err.Error()
		} else {
			w.recordSearchPage = results
			w.recordSearchTotal = total
			w.recordSearchError = ""
		}
	}

	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &w.recordQuery).Placeholder("搜索名称、备注或标签（#标签）").FillWidth()
		ui.Select(c, &w.recordStateFilter, []string{"全部", "待办", "进行中", "已完成", "已取消"}).Width(150)
		ui.Select(c, &w.recordCategoryFilter, categoryOptions).Width(180)
		if ui.PrimaryButton(c, "添加任务").Clicked() {
			w.openNewRecordEditor()
		}
	})
	ui.Column(c).FillWidth().Padding(16).Gap(10).
		Border(1, ui.RGB(210, 215, 225)).Radius(10).Children(func() {
		ui.Text(c, "任务记录").FontSize(16).Bold()
		const pageSize = 15
		pageCount := max(1, (w.recordSearchTotal+pageSize-1)/pageSize)
		if w.recordPageNumber > pageCount {
			w.recordPageNumber = pageCount
		}
		if w.recordPageNumber < 1 {
			w.recordPageNumber = 1
		}
		if w.recordSearchError != "" {
			ui.Text(c, w.recordSearchError).FontSize(13)
			return
		}
		if len(w.recordSearchPage) == 0 {
			ui.Text(c, "没有匹配的任务记录。").FontSize(13)
		}
		for _, record := range w.recordSearchPage {
			card := ui.Column(c).FillWidth().Padding(12).Gap(6).
				Border(1, ui.RGB(225, 228, 235)).Radius(8)
			card.Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, record.Name).Bold().Grow(1)
					ui.Text(c, recordStateLabel(record.State)).FontSize(12)
					if ui.Button(c, "详情").Clicked() {
						w.openRecordEditor(record.ID)
					}
				})
				if record.Remark != "" {
					ui.Text(c, record.Remark).FontSize(12)
				}
				ui.Row(c).FillWidth().Gap(12).Children(func() {
					if record.Category != "" {
						ui.Text(c, record.Category).FontSize(11)
					}
					if record.Labels != "" {
						ui.Text(c, formatRecordLabels(record.Labels)).FontSize(11)
					}
					ui.Text(c, displayOptionalTime(record.Start)).FontSize(11)
				})
			})
			if card.Clicked() {
				w.openRecordEditor(record.ID)
			}
		}
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "上一页").Clicked() && w.recordPageNumber > 1 {
				w.recordPageNumber--
			}
			ui.Text(c, fmt.Sprintf("第 %d / %d 页 · %d 条", w.recordPageNumber, pageCount, w.recordSearchTotal))
			if ui.Button(c, "下一页").Clicked() && w.recordPageNumber < pageCount {
				w.recordPageNumber++
			}
		})
	})
}

func (w *Workspace) openNewRecordEditor() {
	now := time.Now().Format("2006-01-02 15:04:05")
	w.recordDialogAction = store.SourceboxAction{
		Type: "record", State: "todo", Start: &now, CreateTime: &now,
	}
	w.recordDialogName = ""
	w.recordDialogRemark = ""
	w.recordDialogCategory = ""
	w.recordDialogLabels = ""
	w.recordDialogRefs = ""
	w.recordDialogStart = now
	w.recordDialogEnd = ""
	w.recordDialogDuration = ""
	w.recordDialogState = "待办"
	w.recordDialogComments = nil
	w.recordDialogChecklists = nil
	w.recordChecklistName = ""
	w.recordChecklistLast = ""
	w.recordCommentInput = ""
	w.recordCommentTab = 0
	w.recordDialogOpen = true
}

func (w *Workspace) openRecordEditor(id string) {
	action, err := w.services.GetRecord(id)
	if err != nil {
		w.message = "读取任务详情失败：" + err.Error()
		return
	}
	w.recordDialogAction = action
	w.recordDialogName = action.Name
	w.recordDialogRemark = stringValue(action.Remark)
	w.recordDialogCategory = stringValue(action.Category)
	w.recordDialogLabels = stringValue(action.Labels)
	w.recordDialogRefs = stringValue(action.Refs)
	w.recordDialogStart = stringValue(action.Start)
	w.recordDialogEnd = stringValue(action.End)
	w.recordDialogDuration = ""
	if action.Duration != nil {
		w.recordDialogDuration = strconv.FormatFloat(float64(*action.Duration)/3600, 'f', -1, 64)
	}
	w.recordDialogState = recordStateLabel(action.State)
	w.recordChecklistName = ""
	w.recordChecklistLast = ""
	w.recordCommentInput = ""
	w.recordCommentTab = 0
	w.loadRecordDetails()
	w.recordDialogOpen = true
}

func (w *Workspace) loadRecordDetails() {
	if w.recordDialogAction.ID == "" {
		return
	}
	comments, err := w.services.RecordComments(w.recordDialogAction.ID)
	if err != nil {
		w.message = "读取任务回复失败：" + err.Error()
		return
	}
	checklists, err := w.services.RecordChecklists(w.recordDialogAction.ID)
	if err != nil {
		w.message = "读取任务 Checklist 失败：" + err.Error()
		return
	}
	w.recordDialogComments = comments
	w.recordDialogChecklists = make([]*store.SourceboxChecklist, 0, len(checklists))
	for i := range checklists {
		item := checklists[i]
		w.recordDialogChecklists = append(w.recordDialogChecklists, &item)
	}
}

func (w *Workspace) saveRecord() {
	state, ok := recordStateCode(w.recordDialogState)
	if !ok {
		w.message = "请选择有效的任务状态。"
		return
	}
	action := w.recordDialogAction
	action.Name = w.recordDialogName
	action.Type = "record"
	action.State = state
	action.Remark = optionalString(w.recordDialogRemark)
	action.Category = optionalString(w.recordDialogCategory)
	action.Labels = optionalString(w.recordDialogLabels)
	action.Refs = optionalString(w.recordDialogRefs)
	action.Start = optionalString(w.recordDialogStart)
	action.End = optionalString(w.recordDialogEnd)
	if err := w.services.SaveRecord(action, w.recordDialogDuration); err != nil {
		w.message = "保存任务失败：" + err.Error()
		return
	}
	w.recordDialogOpen = false
	w.refresh()
	w.message = "任务已保存；前往设置同步到服务端。"
	w.syncAfterSave("任务")
}

func (w *Workspace) recordDetails(c *ui.Context) {
	ui.Divider(c)
	ui.Text(c, "Checklist").FontSize(16).Bold()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &w.recordChecklistName).Placeholder("Checklist 名称").FillWidth()
		ui.TextInput(c, &w.recordChecklistLast).Placeholder("目标值").Width(100)
		if ui.Button(c, "添加").Clicked() {
			last, err := strconv.Atoi(strings.TrimSpace(w.recordChecklistLast))
			if err != nil || last < 0 {
				w.message = "Checklist 目标值必须是非负整数。"
				return
			}
			if err := w.services.SaveRecordChecklist(store.SourceboxChecklist{
				ActionID: w.recordDialogAction.ID, Content: w.recordChecklistName,
				First: 0, Last: last, Current: 0,
			}); err != nil {
				w.message = "添加 Checklist 失败：" + err.Error()
				return
			}
			w.recordChecklistName, w.recordChecklistLast = "", ""
			w.loadRecordDetails()
			w.message = "Checklist 已保存；前往设置同步到服务端。"
			w.syncAfterSave("Checklist")
		}
	})
	if len(w.recordDialogChecklists) == 0 {
		ui.Text(c, "还没有 Checklist。").FontSize(12)
	}
	for _, checklist := range w.recordDialogChecklists {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, checklist.Content).Grow(1)
			ui.Text(c, fmt.Sprintf("%d / %d", checklist.Current, checklist.Last)).FontSize(12)
			if ui.Button(c, "−").Clicked() && checklist.Current > checklist.First {
				checklist.Current--
				w.saveChecklist(*checklist)
			}
			if ui.Button(c, "+").Clicked() && checklist.Current < checklist.Last {
				checklist.Current++
				w.saveChecklist(*checklist)
			}
			if ui.Button(c, "删除").Clicked() {
				if err := w.services.DeleteRecordChecklist(checklist.ID); err != nil {
					w.message = "删除 Checklist 失败：" + err.Error()
				} else {
					w.loadRecordDetails()
					w.message = "Checklist 已删除；前往设置同步到服务端。"
					w.syncAfterSave("Checklist")
				}
			}
		})
	}
	ui.Divider(c)
	ui.Text(c, "回复").FontSize(16).Bold()
	ui.TextArea(c, &w.recordCommentInput).Placeholder("添加回复").Height(70).FillWidth()
	if ui.Button(c, "添加回复").Clicked() {
		if err := w.services.AddRecordComment(w.recordDialogAction.ID, w.recordCommentInput); err != nil {
			w.message = "添加回复失败：" + err.Error()
		} else {
			w.recordCommentInput = ""
			w.loadRecordDetails()
			w.message = "回复已添加；前往设置同步到服务端。"
			w.syncAfterSave("回复")
		}
	}
	ui.Row(c).Gap(8).Children(func() {
		if w.recordCommentTab == 0 {
			ui.PrimaryButton(c, "回复")
		} else if ui.Button(c, "回复").Clicked() {
			w.recordCommentTab = 0
		}
		if w.recordCommentTab == 1 {
			ui.PrimaryButton(c, "系统")
		} else if ui.Button(c, "系统").Clicked() {
			w.recordCommentTab = 1
		}
	})
	comments := make([]store.SourceboxActionComment, 0)
	for _, comment := range w.recordDialogComments {
		isSystem := strings.HasPrefix(comment.Content, "sys-")
		if (w.recordCommentTab == 1) == isSystem {
			comments = append(comments, comment)
		}
	}
	if len(comments) == 0 {
		emptyMessage := "还没有回复。"
		if w.recordCommentTab == 1 {
			emptyMessage = "还没有系统消息。"
		}
		ui.Text(c, emptyMessage).FontSize(12)
	}
	for _, comment := range comments {
		ui.Column(c).FillWidth().Gap(3).Padding(6).Children(func() {
			ui.Text(c, comment.Content).FontSize(13)
			ui.Text(c, displayOptionalTime(stringValue(comment.CreateTime))).FontSize(11)
		})
	}
}

func (w *Workspace) saveChecklist(checklist store.SourceboxChecklist) {
	if err := w.services.SaveRecordChecklist(checklist); err != nil {
		w.message = "更新 Checklist 失败：" + err.Error()
		return
	}
	w.loadRecordDetails()
	w.message = "Checklist 已更新；前往设置同步到服务端。"
	w.syncAfterSave("Checklist")
}

func (w *Workspace) openTodoEditor(id string) {
	todo, err := w.services.GetTodo(id)
	if err != nil {
		w.message = "读取待办详情失败：" + err.Error()
		return
	}
	w.todoDialogID = todo.ID
	w.todoDialogTitle = todo.Name
	w.todoDialogRemark = stringValue(todo.Remark)
	w.todoDialogState = todoStateLabel(todo.State)
	w.todoDialogStart = stringValue(todo.Start)
	w.todoDialogEnd = stringValue(todo.End)
	w.todoDialogCreated = stringValue(todo.CreateTime)
	w.todoDialogOpen = true
}

func todoStateLabel(state string) string {
	switch state {
	case "doing":
		return "进行中"
	case "done":
		return "已完成"
	case "cancel":
		return "已取消"
	default:
		return "待办"
	}
}

func todoStateCode(label string) (string, bool) {
	switch label {
	case "待办":
		return "todo", true
	case "进行中":
		return "doing", true
	case "已完成":
		return "done", true
	case "已取消":
		return "cancel", true
	default:
		return "", false
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func displayOptionalTime(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

func optionalString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func recordStateLabel(state string) string {
	switch state {
	case "doing":
		return "进行中"
	case "done":
		return "已完成"
	case "cancel":
		return "已取消"
	default:
		return "待办"
	}
}

func formatRecordLabels(labels string) string {
	parts := strings.Split(labels, ",")
	formatted := make([]string, 0, len(parts))
	for _, label := range parts {
		if label = strings.TrimSpace(label); label != "" {
			formatted = append(formatted, "#"+label)
		}
	}
	return strings.Join(formatted, " ")
}

func recordStateCode(label string) (string, bool) {
	switch label {
	case "待办":
		return "todo", true
	case "进行中":
		return "doing", true
	case "已完成":
		return "done", true
	case "已取消":
		return "cancel", true
	default:
		return "", false
	}
}

func isErrorMessage(message string) bool {
	for _, marker := range []string{"失败", "错误", "不能为空", "必须", "无效", "请选择", "尚未就绪", "当前计时"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	if strings.HasPrefix(message, "HTTP ") {
		var status int
		if _, err := fmt.Sscanf(message, "HTTP %d", &status); err == nil {
			return status >= 400
		}
	}
	return false
}

func (w *Workspace) showActions(c *ui.Context, actionType string) {
	actions := w.habitActions
	if actionType != "habit" {
		var err error
		actions, err = w.services.ListSourceboxActions(actionType, 20)
		if err != nil {
			w.message = "读取行动记录失败：" + err.Error()
			return
		}
	}
	if len(actions) == 0 {
		return
	}
	w.showActionList(c, "行动记录", "Android 行动记录", actions, false)
}

func (w *Workspace) showActionList(
	c *ui.Context, title, detail string, actions []store.SourceboxActionSummary, markRecommendations bool,
) {
	w.panel(c, title, detail, func() {
		if len(actions) == 0 {
			ui.Text(c, "暂无数据。").FontSize(12)
			return
		}
		for _, action := range actions {
			ui.Column(c).FillWidth().Padding(12).Gap(6).
				Border(1, ui.RGB(225, 228, 235)).Radius(8).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					if markRecommendations && w.isRecommendedAction(action.ID) {
						ui.Text(c, "★").FontSize(15)
					}
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, action.Name).Bold()
						if action.Remark != "" {
							ui.Text(c, action.Remark).FontSize(12)
						}
					})
					ui.Text(c, action.State).FontSize(12)
					ui.Text(c, action.Start).FontSize(12)
				})
			})
		}
	})
}

func (w *Workspace) recommendationButton(c *ui.Context, actionID string) {
	label := "☆ 推荐"
	disabled := false
	if actionID == "" {
		label = "保存后推荐"
		disabled = true
	} else if w.isRecommendedAction(actionID) {
		label = "★ 已推荐"
		disabled = true
	}
	if ui.Button(c, label).Disabled(disabled).Clicked() {
		if err := w.services.RecommendSourceboxAction(actionID); err != nil {
			w.message = "推荐失败：" + err.Error()
			return
		}
		w.refresh()
		if w.message == "" {
			w.message = "已推荐到首页。"
		}
		w.syncAfterSave("推荐")
	}
}

func (w *Workspace) isRecommendedAction(actionID string) bool {
	for _, recommendedID := range w.recommendedActionIDs {
		if recommendedID == actionID {
			return true
		}
	}
	return false
}

func (w *Workspace) settingsPage(c *ui.Context) {
	w.panel(c, "后端连接", "", func() {
		ui.TextInput(c, &w.backend).Placeholder("https://api.example.com").Label("后端根地址").FillWidth()
		ui.TextInput(c, &w.username).Placeholder("可选").Label("用户名").FillWidth()
		ui.TextInput(c, &w.password).Placeholder("可选").Label("密码").Password().FillWidth()
		if ui.PrimaryButton(c, "保存连接").Clicked() {
			if err := w.services.SetBackendCredentials(w.backend, w.username, w.password); err != nil {
				w.message = "保存失败：" + err.Error()
			} else {
				w.password = ""
				w.message = "连接设置已保存。密码仅在本次运行期间保留。"
			}
		}
		ui.Divider(c)
		if ui.Button(c, "检测服务状态").Clicked() {
			w.backendStatus = ""
			w.message = ""
			result, err := w.services.RequestBackend("GET", "/health", "")
			if err != nil {
				w.message = "请求失败：" + err.Error()
			} else {
				w.backendStatus = fmt.Sprintf("HTTP %d\n%s", result.StatusCode, result.Body)
			}
		}
		if w.backendStatus != "" {
			ui.Text(c, w.backendStatus).FontSize(12)
		}
	})
	if !w.sourceboxCLIPathLoaded {
		path, err := w.services.SourceboxCLIPath()
		w.sourceboxCLIPathLoaded = true
		if err != nil {
			w.message = "读取 Sourcebox 命令路径失败：" + err.Error()
		} else {
			w.sourceboxCLIPath = path
		}
	}
	w.panel(c, "Sourcebox 命令", "可填写可执行文件路径；留空时从 PATH 搜索。", func() {
		ui.TextInput(c, &w.sourceboxCLIPath).
			Placeholder("/home/user/.local/bin/sourcebox 或 ~/bin/sourcebox").FillWidth()
		if ui.PrimaryButton(c, "保存命令路径").Clicked() {
			if err := w.services.SetSourceboxCLIPath(w.sourceboxCLIPath); err != nil {
				w.message = "保存 Sourcebox 命令路径失败：" + err.Error()
			} else {
				path, err := w.services.SourceboxCLIPath()
				if err != nil {
					w.message = "读取已保存的 Sourcebox 命令路径失败：" + err.Error()
				} else {
					w.sourceboxCLIPath = path
					if path == "" {
						w.message = "命令路径已清除，将从 PATH 搜索 sourcebox。"
					} else {
						w.message = "Sourcebox 命令路径已保存。"
					}
				}
			}
		}
	})
	w.panel(c, "数据同步", "通过后端 API 同步应用数据。", func() {
		if w.syncMessage != "" {
			ui.Text(c, w.syncMessage).FontSize(13)
		}
		ui.Row(c).Gap(10).Children(func() {
			if ui.PrimaryButton(c, "增量同步").Clicked() {
				w.sync()
			}
			if ui.Button(c, "清空数据库").Clicked() {
				w.clearDatabaseDialogOpen = true
			}
			if ui.Button(c, "全量同步").Clicked() {
				w.fullSync()
			}
		})
	})
	w.panel(c, "关于", "", func() {
		ui.Text(c, app.About()).FontSize(12)
	})
}

func (w *Workspace) clearDatabase() {
	if err := w.services.ClearDatabase(); err != nil {
		w.message = "清空数据库失败：" + err.Error()
		w.clearDatabaseDialogOpen = false
		return
	}
	w.clearDatabaseDialogOpen = false
	w.refresh()
	w.SetClipboardEntries(nil)
	if w.clipboardManager != nil {
		if err := w.clipboardManager.Reload(); err != nil {
			w.message = "刷新剪贴板历史失败：" + err.Error()
			return
		}
	}
	if w.message == "" {
		w.message = "本地数据库已清空。"
	}
}

func (w *Workspace) panel(c *ui.Context, title, detail string, body func()) {
	ui.Column(c).FillWidth().Padding(16).Gap(10).
		Border(1, ui.RGB(210, 215, 225)).Radius(10).Children(func() {
		ui.Text(c, title).FontSize(16).Bold()
		if detail != "" {
			ui.Text(c, detail).FontSize(12)
		}
		body()
	})
}

func (w *Workspace) refresh() {
	recommendedActionIDs, err := w.services.ListRecommendedSourceboxActionIDs()
	if err != nil {
		w.message = "读取推荐行动失败：" + err.Error()
		return
	}
	todos, err := w.services.ListSourceboxActions("todo", 0)
	if err != nil {
		w.message = "读取待办失败：" + err.Error()
		return
	}
	timerRules, err := w.services.ListSourceboxActions("timer", 0)
	if err != nil {
		w.message = "读取番茄钟规则失败：" + err.Error()
		return
	}
	habitActions, err := w.services.ListSourceboxActions("habit", 20)
	if err != nil {
		w.message = "读取习惯记录失败：" + err.Error()
		return
	}
	notes, err := w.services.ListSourceboxNotes(100)
	if err != nil {
		w.message = "读取便笺失败：" + err.Error()
		return
	}
	recommendedCommandIDs, err := w.services.ListRecommendedSourceboxCommandIDs()
	if err != nil {
		w.message = "读取推荐命令失败：" + err.Error()
		return
	}
	w.recommendedActionIDs = recommendedActionIDs
	w.recommendedCommandIDs = recommendedCommandIDs
	w.todos, w.notes = todos, notes
	w.timerRules, w.habitActions = timerRules, habitActions
	w.bookSearchLoaded = false
	w.commandSearchKey = ""
	w.recordSearchLoadedKey = ""
	w.habitSearchKey = ""
	w.recordCategoriesLoaded = false
	w.actionSearchOptionsLoaded = false
	w.timerDailyStatsLoaded = false
	w.todayDataDate = ""
	if err := w.loadTodayData(time.Now().Format("2006-01-02")); err != nil {
		w.message = "读取今日数据失败：" + err.Error()
		return
	}
	w.message = ""
}

func (w *Workspace) sync() {
	counts, err := w.services.SyncSourceboxData()
	if err != nil {
		w.syncMessage = "增量同步失败：" + err.Error()
		return
	}
	w.refresh()
	w.syncMessage = fmt.Sprintf("增量同步完成：%d 条行动。", counts.Actions)
}

func (w *Workspace) syncAfterSave(operation string) {
	window := w.mainWindow
	w.syncMessage = "正在进行保存后增量同步…"
	go func() {
		counts, err := w.services.SyncSourceboxData()
		if window == nil {
			return
		}
		window.Update(func() {
			if err != nil {
				w.syncMessage = "保存后增量同步失败：" + err.Error()
				w.message = w.syncMessage
				return
			}
			w.refresh()
			if w.message != "" {
				w.syncMessage = "保存后同步完成，但刷新本地数据失败：" + w.message
				return
			}
			w.syncMessage = fmt.Sprintf("%s保存后增量同步完成：%d 条行动。", operation, counts.Actions)
		})
	}()
}

func (w *Workspace) syncOnStartup() {
	if w.startupSyncStarted {
		return
	}
	w.startupSyncStarted = true
	w.syncMessage = "正在进行启动同步…"
	window := w.mainWindow
	go func() {
		counts, err := w.services.SyncSourceboxData()
		if window == nil {
			return
		}
		window.Update(func() {
			if err != nil {
				w.syncMessage = "启动同步失败：" + err.Error()
				w.message = w.syncMessage
				return
			}
			w.refresh()
			if w.message != "" {
				w.syncMessage = "同步完成，但刷新本地数据失败：" + w.message
				return
			}
			w.syncMessage = fmt.Sprintf("启动同步完成：%d 条行动。", counts.Actions)
		})
	}()
}

func (w *Workspace) fullSync() {
	counts, err := w.services.FullSyncSourceboxData()
	if err != nil {
		w.syncMessage = "全量同步失败：" + err.Error()
		return
	}
	w.refresh()
	w.syncMessage = fmt.Sprintf("全量同步完成：%d 条行动。", counts.Actions)
}

func (w *Workspace) loadTimerPreferences() {
	workMinutes, breakMinutes, err := w.services.TimerSettings()
	if err != nil {
		w.message = "读取计时设置失败：" + err.Error()
		return
	}
	w.timerWorkMinutes, w.timerBreakMinutes = workMinutes, breakMinutes
	w.timerWorkInput, w.timerBreakInput = strconv.Itoa(workMinutes), strconv.Itoa(breakMinutes)
	w.timerRemaining = time.Duration(workMinutes) * time.Minute
	w.syncPomodoroTray()
}

func (w *Workspace) setTimerMinutes(workMinutes, breakMinutes int) {
	if workMinutes < 1 || workMinutes > 240 || breakMinutes < 1 || breakMinutes > 240 {
		return
	}
	w.timerWorkMinutes, w.timerBreakMinutes = workMinutes, breakMinutes
	w.timerRemaining = time.Duration(workMinutes) * time.Minute
	w.syncPomodoroTray()
}

func (w *Workspace) startPomodoro() {
	if w.timerSaving || w.timerRunning {
		return
	}
	if w.timerPaused {
		w.timerPaused = false
		w.timerRunning = true
		w.timerDeadline = time.Now().Add(w.timerRemaining)
		w.timerPhaseStarted = time.Now()
		w.startTimerTicker()
		w.syncPomodoroTray()
		return
	}
	workMinutes, err := strconv.Atoi(strings.TrimSpace(w.timerWorkInput))
	if err != nil {
		w.message = "专注时长必须是 1 到 240 之间的整数。"
		return
	}
	breakMinutes, err := strconv.Atoi(strings.TrimSpace(w.timerBreakInput))
	if err != nil {
		w.message = "休息时长必须是 1 到 240 之间的整数。"
		return
	}
	if workMinutes < 1 || workMinutes > 240 || breakMinutes < 1 || breakMinutes > 240 {
		w.message = "专注和休息时长必须在 1 到 240 分钟之间。"
		return
	}
	w.setTimerMinutes(workMinutes, breakMinutes)
	w.saveTimerRule(true)
}

func (w *Workspace) pausePomodoro() {
	if !w.timerRunning || !w.timerWorkPhase {
		return
	}
	w.timerRemaining = max(time.Until(w.timerDeadline), 0)
	w.timerElapsed += time.Since(w.timerPhaseStarted)
	w.timerRunning = false
	w.timerPaused = true
	w.stopTimerTicker()
	w.syncPomodoroTray()
}

func (w *Workspace) resetPomodoro() {
	if w.restOverlay != nil && !w.restOverlay.IsDestroyed() {
		w.message = "请通过休息遮罩上的按钮返回计时器后再重置。"
		return
	}
	if w.timerRunning || w.timerPaused {
		w.saveCurrentTimerPhase()
	}
	w.stopTimerTicker()
	w.timerRunning = false
	w.timerPaused = false
	w.timerWorkPhase = true
	w.timerBreakCompleted = false
	w.timerElapsed = 0
	w.timerRemaining = time.Duration(w.timerWorkMinutes) * time.Minute
	w.message = "计时已重置。"
	w.syncPomodoroTray()
}

func (w *Workspace) saveTimerRule(startAfterSave bool) {
	if w.timerSaving {
		return
	}
	workMinutes, err := strconv.Atoi(strings.TrimSpace(w.timerWorkInput))
	if err != nil {
		w.message = "专注时长必须是 1 到 240 之间的整数。"
		return
	}
	breakMinutes, err := strconv.Atoi(strings.TrimSpace(w.timerBreakInput))
	if err != nil {
		w.message = "休息时长必须是 1 到 240 之间的整数。"
		return
	}
	if workMinutes < 1 || workMinutes > 240 || breakMinutes < 1 || breakMinutes > 240 {
		w.message = "专注和休息时长必须在 1 到 240 分钟之间。"
		return
	}
	if strings.TrimSpace(w.timerName) == "" {
		w.message = "规则名称不能为空。"
		return
	}
	if w.mainWindow == nil {
		w.message = "计时器窗口尚未就绪。"
		return
	}
	w.timerSaving = true
	w.message = "正在保存计时规则…"
	w.syncPomodoroTray()
	id, name := w.timerRuleID, strings.TrimSpace(w.timerName)
	go func() {
		action, err := w.services.SaveTimerRule(id, name, workMinutes, breakMinutes)
		w.mainWindow.Update(func() {
			w.timerSaving = false
			if err != nil {
				w.message = "保存计时规则失败：" + err.Error()
				w.syncPomodoroTray()
				return
			}
			w.timerRuleID = action.ID
			w.timerName = action.Name
			w.setTimerMinutes(workMinutes, breakMinutes)
			w.refresh()
			w.message = "计时规则已保存。"
			w.syncAfterSave("计时规则")
			if startAfterSave {
				w.beginTimerPhase(true, time.Duration(workMinutes)*time.Minute)
			} else {
				w.syncPomodoroTray()
			}
		})
	}()
}

func (w *Workspace) beginTimerPhase(isWork bool, duration time.Duration) {
	w.stopTimerTicker()
	w.timerWorkPhase = isWork
	w.timerRunning = true
	w.timerPaused = false
	w.timerRemaining = duration
	w.timerElapsed = 0
	w.timerPhaseStarted = time.Now()
	w.timerDeadline = w.timerPhaseStarted.Add(duration)
	w.startTimerTicker()
	w.syncPomodoroTray()
}

func (w *Workspace) startTimerTicker() {
	w.stopTimerTicker()
	w.timerGeneration++
	generation := w.timerGeneration
	stop := make(chan struct{})
	w.timerStop = stop
	window := w.mainWindow
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if window == nil {
					return
				}
				window.Update(func() {
					if generation != w.timerGeneration || !w.timerRunning {
						return
					}
					remaining := time.Until(w.timerDeadline)
					if remaining <= 0 {
						if w.timerWorkPhase {
							w.finishWorkPhase()
						} else {
							w.finishBreakPhase()
						}
						return
					}
					w.timerRemaining = (remaining + time.Second - 1) / time.Second * time.Second
					if w.restOverlay != nil {
						w.restOverlay.Invalidate()
					}
					w.syncPomodoroTray()
				})
			}
		}
	}()
}

func (w *Workspace) stopTimerTicker() {
	if w.timerStop != nil {
		close(w.timerStop)
		w.timerStop = nil
	}
	w.timerGeneration++
}

func (w *Workspace) finishWorkPhase() {
	w.saveCurrentTimerPhase()
	w.notifyTimer("专注时间结束", "休息时间到了，请放松一下。", "work")
	w.timerWorkPhase = false
	w.timerBreakCompleted = false
	w.timerRemaining = time.Duration(w.timerBreakMinutes) * time.Minute
	w.timerElapsed = 0
	w.timerPhaseStarted = time.Now()
	w.timerDeadline = w.timerPhaseStarted.Add(w.timerRemaining)
	w.openRestOverlay()
	w.syncPomodoroTray()
}

func (w *Workspace) finishBreakPhase() {
	w.saveCurrentTimerPhase()
	w.stopTimerTicker()
	w.timerCycles++
	w.timerRunning = false
	w.timerPaused = false
	w.timerWorkPhase = true
	w.timerBreakCompleted = true
	w.timerElapsed = 0
	w.timerRemaining = 0
	if w.restOverlay != nil {
		w.restOverlay.Invalidate()
	}
	w.notifyTimer("休息时间结束", "可以开始下一轮专注。", "break")
	w.message = "休息时间已结束，点击遮罩按钮返回计时器。"
	w.syncPomodoroTray()
}

func (w *Workspace) dismissRestOverlay() {
	if !w.timerBreakCompleted {
		return
	}
	w.closeRestOverlay()
	w.timerBreakCompleted = false
	w.timerRemaining = time.Duration(w.timerWorkMinutes) * time.Minute
	w.message = "休息已结束，点击“开始”启动下一轮专注。"
	w.syncPomodoroTray()
}

func (w *Workspace) syncPomodoroTray() {
	if w.clipboardManager == nil {
		return
	}
	status := "准备开始"
	switch {
	case w.timerRunning && w.timerWorkPhase:
		status = "专注中"
	case w.timerRunning:
		status = "休息中"
	case w.timerPaused:
		status = "已暂停"
	case w.timerBreakCompleted:
		status = "休息结束"
	}
	canStart := !w.timerRunning && !w.timerSaving &&
		(w.restOverlay == nil || w.restOverlay.IsDestroyed())
	w.clipboardManager.SetPomodoroState(status, formatTimerRemaining(w.timerRemaining), canStart, w.startPomodoro)
}

func (w *Workspace) saveCurrentTimerPhase() {
	if w.timerRuleID == "" {
		return
	}
	elapsed := w.timerElapsed + time.Since(w.timerPhaseStarted)
	duration := time.Duration(w.timerWorkMinutes) * time.Minute
	phase, ruleMinutes := "work", w.timerWorkMinutes
	if !w.timerWorkPhase {
		duration = time.Duration(w.timerBreakMinutes) * time.Minute
		phase, ruleMinutes = "break", w.timerBreakMinutes
	}
	if elapsed > duration {
		elapsed = duration
	}
	id := w.timerRuleID
	window := w.mainWindow
	go func() {
		if err := w.services.SaveTimerPhase(id, phase, elapsed, ruleMinutes); err != nil {
			window.Update(func() {
				w.message = fmt.Sprintf("保存%s阶段记录失败：%s", phaseLabel(phase), err)
			})
			return
		}
		window.Update(func() {
			if w.timerDailyStatsRuleID == id {
				w.timerDailyStatsLoaded = false
			}
			w.syncAfterSave(phaseLabel(phase) + "计时记录")
		})
	}()
}

func (w *Workspace) notifyTimer(title, body, phase string) {
	notice := mygo.NewNotification(mygo.NotificationOptions{
		ID:    fmt.Sprintf("pomodoro-%s-%d", phase, w.timerCycles),
		Title: title, Body: body, Group: "pomodoro",
	})
	window := w.mainWindow
	go func() {
		if err := notice.Show(); err != nil && window != nil {
			window.Update(func() {
				w.message = "系统通知失败：" + err.Error()
			})
		}
	}()
}

func (w *Workspace) openRestOverlay() {
	if w.restOverlay != nil && !w.restOverlay.IsDestroyed() {
		w.restOverlay.Close()
	}
	w.restOverlay = mygo.NewWindow(mygo.WindowOptions{
		Title:           "休息时间",
		FullScreen:      true,
		AlwaysOnTop:     true,
		DisableClose:    true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableMove:     true,
		DisableResize:   true,
		SkipTaskbar:     true,
		BackgroundColor: "#111827",
		Content:         ui.View(w.restView),
	})
}

func (w *Workspace) restView(c *ui.Context) {
	ui.Column(c).Fill().Center().Gap(24).Padding(24).Background(ui.RGB(17, 24, 39)).Children(func() {
		title := "休息时间"
		buttonLabel := "结束休息"
		if w.timerBreakCompleted {
			title = "休息时间结束"
			buttonLabel = "结束休息"
		}
		ui.Text(c, title).FontSize(28).Bold().TextColor(ui.RGB(255, 255, 255))
		ui.Text(c, formatTimerRemaining(w.timerRemaining)).FontSize(72).Bold().TextColor(ui.RGB(255, 255, 255))
		ui.Text(c, "离开屏幕，活动一下身体").FontSize(16).TextColor(ui.RGB(209, 213, 219))
		if ui.PrimaryButton(c, buttonLabel).Disabled(!w.timerBreakCompleted).Clicked() {
			w.dismissRestOverlay()
		}
	})
}

func (w *Workspace) closeRestOverlay() {
	if w.restOverlay != nil && !w.restOverlay.IsDestroyed() {
		w.restOverlay.Close()
	}
	w.restOverlay = nil
}

func parseTimerRule(remark string) (int, int, bool) {
	values := make(map[string]int, 2)
	for _, field := range strings.Split(remark, ";") {
		key, value, ok := strings.Cut(field, ":")
		if !ok {
			continue
		}
		minutes, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil {
			values[strings.TrimSpace(key)] = minutes
		}
	}
	workMinutes, breakMinutes := values["work"], values["break"]
	if workMinutes < 1 || workMinutes > 240 || breakMinutes < 1 || breakMinutes > 240 {
		return 0, 0, false
	}
	return workMinutes, breakMinutes, true
}

func formatTimerRemaining(remaining time.Duration) string {
	seconds := int((remaining + time.Second - 1) / time.Second)
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

func formatTimerMinutes(minutes int64) string {
	if minutes >= 60 {
		return fmt.Sprintf("%d小时%d分钟", minutes/60, minutes%60)
	}
	return fmt.Sprintf("%d 分钟", minutes)
}

func phaseLabel(phase string) string {
	if phase == "work" {
		return "专注"
	}
	return "休息"
}
