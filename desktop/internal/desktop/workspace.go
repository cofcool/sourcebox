package desktop

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/example/thesourcebox-desktop/internal/service"
	"github.com/example/thesourcebox-desktop/internal/store"
)

type Workspace struct {
	services          *service.Services
	page              string
	message           string
	lastRun           string
	backend           string
	username          string
	password          string
	testPath          string
	name              string
	executable        string
	argsJSON          string
	workingDir        string
	timeout           string
	commands          []store.Command
	history           []store.History
	counts            store.SourceboxCounts
	actions           []store.SourceboxActionSummary
	notes             []store.SourceboxNote
	photos            []store.SourceboxPhotoSummary
	mainWindow        *mygo.Window
	timerName         string
	timerWorkInput    string
	timerBreakInput   string
	timerWorkMinutes  int
	timerBreakMinutes int
	timerRuleID       string
	timerRunning      bool
	timerPaused       bool
	timerWorkPhase    bool
	timerRemaining    time.Duration
	timerDeadline     time.Time
	timerPhaseStarted time.Time
	timerElapsed      time.Duration
	timerStop         chan struct{}
	timerGeneration   uint64
	timerCycles       int
	timerSaving       bool
	restOverlay       *mygo.Window
}

func NewWorkspace(services *service.Services) *Workspace {
	w := &Workspace{
		services:          services,
		page:              "today",
		backend:           services.BackendURL(),
		testPath:          "/health",
		argsJSON:          "[]",
		timeout:           "30",
		timerName:         "专注",
		timerWorkInput:    "40",
		timerBreakInput:   "5",
		timerWorkMinutes:  40,
		timerBreakMinutes: 5,
		timerWorkPhase:    true,
		timerRemaining:    40 * time.Minute,
	}
	w.refresh()
	w.loadTimerPreferences()
	for _, action := range w.actions {
		if action.Type == "timer" {
			if workMinutes, breakMinutes, ok := parseTimerRule(action.Remark); ok {
				w.timerRuleID = action.ID
				w.timerName = action.Name
				w.timerWorkMinutes, w.timerBreakMinutes = workMinutes, breakMinutes
				w.timerWorkInput, w.timerBreakInput = strconv.Itoa(workMinutes), strconv.Itoa(breakMinutes)
				w.timerRemaining = time.Duration(workMinutes) * time.Minute
				break
			}
		}
	}
	return w
}

func (w *Workspace) SetMainWindow(window *mygo.Window) {
	w.mainWindow = window
}

func (w *Workspace) View(c *ui.Context) {
	ui.Row(c).Fill().Children(func() {
		ui.Sidebar(c, &w.page, func() {
			ui.SidebarSection(c, "工作空间", nil, func() {
				ui.SidebarItem(c, "today", nil, "今日")
				ui.SidebarItem(c, "todos", nil, "待办")
				ui.SidebarItem(c, "habits", nil, "习惯")
				ui.SidebarItem(c, "tasks", nil, "任务")
				ui.SidebarItem(c, "timer", nil, "番茄钟")
			})
			ui.SidebarSection(c, "更多", nil, func() {
				ui.SidebarItem(c, "notes", nil, "便笺")
				ui.SidebarItem(c, "books", nil, "书籍")
				ui.SidebarItem(c, "photos", nil, "照片")
				ui.SidebarItem(c, "server-tools", nil, "服务端工具")
			})
			ui.SidebarSection(c, "桌面工具", nil, func() {
				ui.SidebarItem(c, "commands", nil, "本地命令")
				ui.SidebarItem(c, "history", nil, "执行历史")
				ui.SidebarItem(c, "settings", nil, "设置")
			})
		}).Width(230).FillHeight()

		ui.Column(c).Fill().Padding(28).Gap(16).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, "TheSourceBox").FontSize(24).Bold()
					ui.Text(c, w.pageTitle()).FontSize(13)
				})
				if ui.Button(c, "增量同步").Clicked() {
					w.sync()
				}
				if ui.Button(c, "全量同步").Clicked() {
					w.fullSync()
				}
			})
			if w.message != "" {
				ui.Text(c, w.message).FontSize(13)
			}
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).FillWidth().Gap(16).Children(func() {
					switch w.page {
					case "today":
						w.today(c)
					case "timer":
						w.timerPage(c)
					case "todos", "habits", "tasks", "notes", "books", "photos", "server-tools":
						w.module(c)
					case "commands":
						w.commandsPage(c)
					case "history":
						w.historyPage(c)
					case "settings":
						w.settingsPage(c)
					default:
						w.page = "today"
						w.today(c)
					}
				})
			})
		})
	})
}

func (w *Workspace) pageTitle() string {
	switch w.page {
	case "today":
		return "今日 · 概览"
	case "todos":
		return "待办"
	case "habits":
		return "习惯"
	case "tasks":
		return "任务"
	case "timer":
		return "番茄钟"
	case "notes":
		return "便笺"
	case "books":
		return "书籍"
	case "photos":
		return "照片与相册"
	case "server-tools":
		return "服务端工具"
	case "commands":
		return "本地命令"
	case "history":
		return "执行历史"
	case "settings":
		return "连接与本地数据设置"
	default:
		return "今日 · 概览"
	}
}

func (w *Workspace) timerPage(c *ui.Context) {
	w.panel(c, "番茄钟规则", "可使用已同步的 Android 计时规则，也可以在下方设置桌面计时。", func() {
		for _, action := range w.actions {
			workMinutes, breakMinutes, ok := parseTimerRule(action.Remark)
			if action.Type != "timer" || !ok {
				continue
			}
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, action.Name).Bold()
					ui.Text(c, fmt.Sprintf("专注 %d 分钟 · 休息 %d 分钟", workMinutes, breakMinutes)).FontSize(12)
				})
				if ui.Button(c, "选择").Clicked() {
					if w.timerRunning || w.timerPaused {
						w.message = "当前计时正在进行，结束或重置后再切换规则。"
					} else {
						w.timerRuleID, w.timerName = action.ID, action.Name
						w.timerWorkMinutes, w.timerBreakMinutes = workMinutes, breakMinutes
						w.timerWorkInput, w.timerBreakInput = strconv.Itoa(workMinutes), strconv.Itoa(breakMinutes)
						w.timerRemaining = time.Duration(workMinutes) * time.Minute
						w.message = "已选择计时规则：" + action.Name
					}
				}
			})
		}
		if w.services.BackendURL() == "" {
			ui.Text(c, "当前离线运行；保存的计时规则和阶段记录仅保存在本机。").FontSize(12)
		}
	})
	w.panel(c, "计时器", "专注结束后自动开始休息；休息期间将显示全屏遮罩。", func() {
		ui.TextInput(c, &w.timerName).Label("规则名称").FillWidth().Disabled(w.timerRunning || w.timerPaused || w.timerSaving)
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.TextInput(c, &w.timerWorkInput).Label("专注（分钟）").Width(180).
				Disabled(w.timerRunning || w.timerPaused || w.timerSaving)
			ui.TextInput(c, &w.timerBreakInput).Label("休息（分钟）").Width(180).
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
		ui.Row(c).Gap(10).Children(func() {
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
}

func (w *Workspace) today(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		w.metric(c, "行动记录", w.counts.Actions, "本地同步缓存")
		w.metric(c, "习惯", w.counts.Habits, "习惯定义")
		w.metric(c, "照片", w.counts.Photos, fmt.Sprintf("%d 个相册", w.counts.PhotoAlbums))
	})
	w.showActions(c, "")
	w.panel(c, "快速操作", "保持 Android 端的主要入口，同时提供桌面本地工具。", func() {
		ui.Row(c).Gap(10).Children(func() {
			if ui.PrimaryButton(c, "增量同步行动和照片").Clicked() {
				w.sync()
			}
			if ui.Button(c, "全量同步").Clicked() {
				w.fullSync()
			}
			if ui.Button(c, "打开本地命令").Clicked() {
				w.page = "commands"
			}
			if ui.Button(c, "连接设置").Clicked() {
				w.page = "settings"
			}
		})
	})
	w.panel(c, "本地命令", "命令和执行历史保存在 SQLite 中。", func() {
		if len(w.commands) == 0 {
			ui.Text(c, "暂无可用命令。").FontSize(13)
		}
		for _, command := range w.commands {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, command.Name).Grow(1)
				if ui.Button(c, "运行").Clicked() {
					w.runCommand(command.ID)
				}
			})
		}
		if w.lastRun != "" {
			ui.TextArea(c, &w.lastRun).ReadOnly(true).Height(140).FillWidth()
		}
	})
}

func (w *Workspace) module(c *ui.Context) {
	var count int
	var description string
	switch w.page {
	case "todos":
		count = w.counts.Todos
		description = "待办和其他行动使用 Android 同源的行动字段，并在导出同步时写入 SQLite。"
	case "habits":
		count = w.counts.Habits
		description = "习惯定义、频率、单位、目标值和打卡清单以独立字段保存。"
	case "tasks":
		count = w.counts.Tasks
		description = "行动名称、类型、状态、分类、标签、时间、评分、评论和清单均有对应列。"
	case "notes":
		count = w.counts.Notes
		description = "便笺表映射 id、content、date、state 字段。"
	case "books":
		count = w.counts.Books
		description = "书籍记录属于行动模型，可在同步的行动记录中按 type 区分。"
	case "photos":
		count = w.counts.Photos
		description = "照片、相册和智能相册使用完整字段映射的 SQLite 表保存。"
	case "server-tools":
		count = w.counts.ActionTypes
		description = "连接到 Sourcebox 后端后，同步行动、行动类型、推荐及照片数据。"
	}
	ui.Text(c, description).FontSize(14)
	w.panel(c, "本地数据", "SQLite 缓存", func() {
		ui.Text(c, fmt.Sprintf("%s：%d", w.pageTitle(), count)).FontSize(20).Bold()
		ui.Text(c, fmt.Sprintf(
			"行动 %d  ·  待办 %d  ·  习惯 %d  ·  便笺 %d  ·  照片 %d  ·  相册 %d",
			w.counts.Actions, w.counts.Todos, w.counts.Habits,
			w.counts.Notes, w.counts.Photos, w.counts.PhotoAlbums,
		)).FontSize(13)
		if w.services.BackendURL() == "" {
			ui.Text(c, "请先在设置中配置后端根地址。").FontSize(12)
		}
		if ui.PrimaryButton(c, "增量同步").Clicked() {
			w.sync()
		}
		if ui.Button(c, "全量同步").Clicked() {
			w.fullSync()
		}
	})
	switch w.page {
	case "todos":
		w.showActions(c, "todo")
	case "habits":
		w.showActions(c, "habit")
	case "tasks":
		w.showActions(c, "record")
	case "books":
		w.showActions(c, "book")
	case "notes":
		w.panel(c, "便笺列表", "", func() {
			if len(w.notes) == 0 {
				ui.Text(c, "本地暂无便笺记录。").FontSize(13)
			}
			for _, note := range w.notes {
				ui.Column(c).FillWidth().Gap(4).Padding(8).Children(func() {
					ui.Text(c, note.Content).FontSize(14)
					date := ""
					if note.Date != nil {
						date = *note.Date
					}
					ui.Text(c, date).FontSize(11)
				})
			}
		})
	case "photos":
		w.panel(c, "照片列表", "", func() {
			if len(w.photos) == 0 {
				ui.Text(c, "本地暂无照片记录。").FontSize(13)
			}
			for _, photo := range w.photos {
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.Text(c, photo.FileName).Grow(1)
					ui.Text(c, photo.RelativePath).FontSize(12)
					ui.Text(c, photo.Status).FontSize(12)
				})
			}
		})
	}
}

func (w *Workspace) showActions(c *ui.Context, actionType string) {
	actions := make([]store.SourceboxActionSummary, 0)
	for _, action := range w.actions {
		if actionType == "" || action.Type == actionType {
			actions = append(actions, action)
		}
		if len(actions) == 20 {
			break
		}
	}
	if len(actions) == 0 {
		return
	}
	w.panel(c, "行动记录", "最近同步的 Android 行动", func() {
		for _, action := range actions {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, action.Name).Bold()
					if action.Remark != "" {
						ui.Text(c, action.Remark).FontSize(12)
					}
				})
				ui.Text(c, action.State).FontSize(12)
				ui.Text(c, action.Start).FontSize(12)
			})
		}
	})
}

func (w *Workspace) commandsPage(c *ui.Context) {
	w.panel(c, "已注册命令", "执行时参数会分别传递，不经过 shell 拼接。", func() {
		for _, command := range w.commands {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, command.Name).Bold()
					if command.Kind == "custom" {
						ui.Text(c, command.Executable).FontSize(12)
					} else {
						ui.Text(c, "内置命令").FontSize(12)
					}
				})
				if ui.PrimaryButton(c, "运行").Clicked() {
					w.runCommand(command.ID)
				}
				if command.Kind == "custom" && ui.Button(c, "删除").Clicked() {
					if err := w.services.DeleteCustomCommand(command.ID); err != nil {
						w.message = "删除失败：" + err.Error()
					} else {
						w.message = "自定义命令已删除。"
						w.refresh()
					}
				}
			})
		}
		if w.lastRun != "" {
			ui.TextArea(c, &w.lastRun).ReadOnly(true).Height(150).FillWidth()
		}
	})
	w.panel(c, "添加自定义命令", "参数使用 JSON 字符串数组。", func() {
		ui.TextInput(c, &w.name).Placeholder("例如：检查状态").Label("名称").FillWidth()
		ui.TextInput(c, &w.executable).Placeholder("git 或 /usr/bin/python3").Label("可执行文件").FillWidth()
		ui.TextArea(c, &w.argsJSON).Label("参数 JSON 数组").Height(90).FillWidth()
		ui.TextInput(c, &w.workingDir).Placeholder("可选").Label("工作目录").FillWidth()
		ui.TextInput(c, &w.timeout).Placeholder("1–300").Label("超时（秒）").Width(180)
		if ui.PrimaryButton(c, "保存命令").Clicked() {
			w.createCommand()
		}
	})
}

func (w *Workspace) historyPage(c *ui.Context) {
	w.panel(c, "最近执行", "最多显示最近 50 条执行历史。", func() {
		if ui.Button(c, "刷新").Clicked() {
			w.refresh()
		}
		if len(w.history) == 0 {
			ui.Text(c, "暂无执行记录。").FontSize(13)
		}
		for _, item := range w.history {
			created, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
			when := item.CreatedAt
			if err == nil {
				when = created.Local().Format("2006-01-02 15:04:05")
			}
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				status := "失败"
				if item.ExitCode == 0 {
					status = "成功"
				}
				ui.Text(c, status).Width(52)
				ui.Text(c, item.Command).Grow(1)
				ui.Text(c, fmt.Sprintf("%d ms", item.DurationMS)).Width(72)
				ui.Text(c, when).Width(155)
			})
		}
	})
}

func (w *Workspace) settingsPage(c *ui.Context) {
	w.panel(c, "后端连接", "兼容 Android 的 Basic Auth；用户名和密码只保存在内存中。", func() {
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
		ui.TextInput(c, &w.testPath).Placeholder("/health").Label("测试路径").FillWidth()
		if ui.Button(c, "发送 GET 请求").Clicked() {
			result, err := w.services.RequestBackend("GET", w.testPath, "")
			if err != nil {
				w.message = "请求失败：" + err.Error()
			} else {
				w.message = fmt.Sprintf("HTTP %d\n%s", result.StatusCode, result.Body)
			}
		}
	})
	w.panel(c, "SQLite 数据表", "已按 Android 数据模型字段建立本地表。", func() {
		ui.Text(c, fmt.Sprintf(
			"行动 %d · 评论 %d · 清单 %d · 习惯 %d · 行动类型 %d · 推荐 %d",
			w.counts.Actions, w.counts.Comments, w.counts.Checklists,
			w.counts.Habits, w.counts.ActionTypes, w.counts.Recommendations,
		)).FontSize(13)
		ui.Text(c, fmt.Sprintf(
			"便笺 %d · 待办 %d · 命令 %d · 照片 %d · 相册 %d · 智能相册 %d",
			w.counts.Notes, w.counts.Todos, w.counts.Commands,
			w.counts.Photos, w.counts.PhotoAlbums, w.counts.SmartAlbums,
		)).FontSize(13)
		if ui.PrimaryButton(c, "同步并保存缓存").Clicked() {
			w.sync()
		}
	})
}

func (w *Workspace) metric(c *ui.Context, title string, value int, detail string) {
	w.panel(c, title, detail, func() {
		ui.Text(c, fmt.Sprint(value)).FontSize(26).Bold()
	})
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
	commands, err := w.services.ListCommands()
	if err != nil {
		w.message = "读取命令失败：" + err.Error()
		return
	}
	history, err := w.services.ListHistory(50)
	if err != nil {
		w.message = "读取历史失败：" + err.Error()
		return
	}
	counts, err := w.services.SourceboxCounts()
	if err != nil {
		w.message = "读取 SQLite 缓存失败：" + err.Error()
		return
	}
	actions, err := w.services.ListSourceboxActions("", 100)
	if err != nil {
		w.message = "读取行动数据失败：" + err.Error()
		return
	}
	notes, err := w.services.ListSourceboxNotes(100)
	if err != nil {
		w.message = "读取便笺失败：" + err.Error()
		return
	}
	photos, err := w.services.ListSourceboxPhotos(100)
	if err != nil {
		w.message = "读取照片数据失败：" + err.Error()
		return
	}
	w.commands, w.history, w.counts = commands, history, counts
	w.actions, w.notes, w.photos = actions, notes, photos
	w.message = ""
}

func (w *Workspace) sync() {
	counts, err := w.services.SyncSourceboxData()
	if err != nil {
		w.message = "增量同步失败：" + err.Error()
		return
	}
	w.counts = counts
	w.refresh()
	w.message = fmt.Sprintf("增量同步完成：%d 条行动、%d 张照片、%d 个相册。", counts.Actions, counts.Photos, counts.PhotoAlbums)
}

func (w *Workspace) fullSync() {
	counts, err := w.services.FullSyncSourceboxData()
	if err != nil {
		w.message = "全量同步失败：" + err.Error()
		return
	}
	w.counts = counts
	w.refresh()
	w.message = fmt.Sprintf("全量同步完成：%d 条行动、%d 张照片、%d 个相册。", counts.Actions, counts.Photos, counts.PhotoAlbums)
}

func (w *Workspace) runCommand(id string) {
	result, err := w.services.RunCommand(id)
	if err != nil {
		w.message = "执行失败：" + err.Error()
		return
	}
	w.lastRun = fmt.Sprintf("%s · 退出码 %d · %d ms\n%s\n%s",
		result.Command, result.ExitCode, result.DurationMS, result.Stdout, result.Stderr)
	w.refresh()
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
}

func (w *Workspace) setTimerMinutes(workMinutes, breakMinutes int) {
	if workMinutes < 1 || workMinutes > 240 || breakMinutes < 1 || breakMinutes > 240 {
		return
	}
	w.timerWorkMinutes, w.timerBreakMinutes = workMinutes, breakMinutes
	w.timerRemaining = time.Duration(workMinutes) * time.Minute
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
}

func (w *Workspace) resetPomodoro() {
	if w.timerRunning || w.timerPaused {
		w.saveCurrentTimerPhase()
	}
	w.stopTimerTicker()
	w.closeRestOverlay()
	w.timerRunning = false
	w.timerPaused = false
	w.timerWorkPhase = true
	w.timerElapsed = 0
	w.timerRemaining = time.Duration(w.timerWorkMinutes) * time.Minute
	w.message = "计时已重置。"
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
	id, name := w.timerRuleID, strings.TrimSpace(w.timerName)
	go func() {
		action, err := w.services.SaveTimerRule(id, name, workMinutes, breakMinutes)
		w.mainWindow.Update(func() {
			w.timerSaving = false
			if err != nil {
				w.message = "保存计时规则失败：" + err.Error()
				return
			}
			w.timerRuleID = action.ID
			w.timerName = action.Name
			w.setTimerMinutes(workMinutes, breakMinutes)
			w.refresh()
			w.message = "计时规则已保存。"
			if startAfterSave {
				w.beginTimerPhase(true, time.Duration(workMinutes)*time.Minute)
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
	w.timerRemaining = time.Duration(w.timerBreakMinutes) * time.Minute
	w.timerElapsed = 0
	w.timerPhaseStarted = time.Now()
	w.timerDeadline = w.timerPhaseStarted.Add(w.timerRemaining)
	w.openRestOverlay()
}

func (w *Workspace) finishBreakPhase() {
	w.saveCurrentTimerPhase()
	w.stopTimerTicker()
	w.timerCycles++
	w.timerRunning = false
	w.timerPaused = false
	w.timerWorkPhase = true
	w.timerElapsed = 0
	w.timerRemaining = time.Duration(w.timerWorkMinutes) * time.Minute
	w.closeRestOverlay()
	w.notifyTimer("休息时间结束", "可以开始下一轮专注。", "break")
	w.message = "休息结束，点击“开始”启动下一轮专注。"
}

func (w *Workspace) endBreakAndStartNext() {
	if !w.timerRunning || w.timerWorkPhase {
		return
	}
	w.finishBreakPhase()
	w.beginTimerPhase(true, time.Duration(w.timerWorkMinutes)*time.Minute)
	w.message = "已结束休息，开始新一轮专注。"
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
	go func() {
		if err := w.services.SaveTimerPhase(id, phase, elapsed, ruleMinutes); err != nil {
			w.mainWindow.Update(func() {
				w.message = fmt.Sprintf("保存%s阶段记录失败：%s", phaseLabel(phase), err)
			})
		}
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
		Title:           "TheSourceBox · 休息时间",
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
		ui.Text(c, "休息时间").FontSize(28).Bold().TextColor(ui.RGB(255, 255, 255))
		ui.Text(c, formatTimerRemaining(w.timerRemaining)).FontSize(72).Bold().TextColor(ui.RGB(255, 255, 255))
		ui.Text(c, "离开屏幕，活动一下身体").FontSize(16).TextColor(ui.RGB(209, 213, 219))
		if ui.PrimaryButton(c, "结束休息，开始下一轮").Clicked() {
			w.endBreakAndStartNext()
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

func phaseLabel(phase string) string {
	if phase == "work" {
		return "专注"
	}
	return "休息"
}

func (w *Workspace) createCommand() {
	timeout := 30
	if _, err := fmt.Sscanf(w.timeout, "%d", &timeout); err != nil {
		w.message = "超时秒数必须是 1 到 300 之间的整数。"
		return
	}
	if _, err := w.services.CreateCustomCommand(w.name, w.executable, w.argsJSON, w.workingDir, timeout); err != nil {
		w.message = "保存命令失败：" + err.Error()
		return
	}
	w.name, w.executable, w.argsJSON, w.workingDir = "", "", "[]", ""
	w.message = "自定义命令已保存。"
	w.refresh()
}
