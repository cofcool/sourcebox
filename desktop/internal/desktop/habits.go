package desktop

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/example/thesourcebox-desktop/internal/store"
)

func (w *Workspace) habitPage(c *ui.Context) {
	if w.habitState == "" {
		w.habitState = "doing"
	}
	if w.habitStatsPeriod == "" {
		w.habitStatsPeriod = "月"
	}
	stateLabel := "活动中"
	if w.habitState == "cancel" {
		stateLabel = "已归档"
	}
	key := strings.ToLower(strings.TrimSpace(w.habitQuery)) + "\x00" + w.habitState
	if key != w.habitSearchKey {
		w.habitSearchKey = key
		records, err := w.services.ListSourceboxHabits(w.habitQuery, w.habitState)
		if err != nil {
			w.habitRecords = nil
			w.habitSearchError = "读取习惯失败：" + err.Error()
		} else {
			w.habitRecords = records
			w.habitSearchError = ""
		}
	}

	w.panel(c, "习惯管理", "记录每日打卡或数值进度；归档的习惯仍可查看历史。", func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &w.habitQuery).Placeholder("搜索习惯名称").FillWidth()
			ui.Select(c, &stateLabel, []string{"活动中", "已归档"}).Width(140)
			if ui.PrimaryButton(c, "新建习惯").Clicked() {
				w.openHabitEditor(nil)
			}
			if stateLabel == "活动中" {
				w.habitState = "doing"
			} else {
				w.habitState = "cancel"
			}
		})
		if w.habitSearchError != "" {
			ui.Text(c, w.habitSearchError).FontSize(13)
			return
		}
		if len(w.habitRecords) == 0 {
			ui.Text(c, "暂无习惯记录。").FontSize(13)
			return
		}
		for i := range w.habitRecords {
			record := w.habitRecords[i]
			w.habitCard(c, record)
		}
	})
}

func (w *Workspace) habitCard(c *ui.Context, record store.SourceboxHabitRecord) {
	today := time.Now().Format("2006-01-02")
	current, hasToday := habitValueOnDate(record, today)
	if w.habitValueInputs == nil {
		w.habitValueInputs = make(map[string]string)
	}
	if _, ok := w.habitValueInputs[record.Action.ID]; !ok {
		w.habitValueInputs[record.Action.ID] = ""
	}
	ui.Column(c).FillWidth().Padding(14).Gap(8).
		Border(1, ui.RGB(225, 228, 235)).Radius(9).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, record.Action.Name).FontSize(16).Bold()
				ui.Text(c, habitTypeLabel(record.Habit.Category)+" · "+habitFrequencyLabel(record.Habit)).
					FontSize(12)
			})
			if ui.Button(c, "详情与统计").Clicked() {
				w.openHabitEditor(&record)
			}
			state, label := "cancel", "归档"
			if record.Action.State == "cancel" {
				state, label = "doing", "恢复"
			}
			if ui.Button(c, label).Clicked() {
				record.Action.State = state
				if err := w.services.SaveSourceboxHabit(record); err != nil {
					w.message = "更新习惯状态失败：" + err.Error()
				} else {
					w.habitSearchKey = ""
					w.message = "习惯状态已更新；前往设置同步到服务端。"
					w.syncAfterSave("习惯状态")
				}
			}
		})
		if note := sourceboxString(record.Habit.Note); note != "" {
			ui.Text(c, note).FontSize(12)
		}
		w.habitRecentStatus(c, record)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if record.Habit.Category == "check" {
				label := "今日打卡"
				if hasToday && current == 1 {
					label = "取消今日打卡"
				}
				if ui.PrimaryButton(c, label).Clicked() {
					value := 1
					if hasToday && current == 1 {
						value = 0
					}
					w.saveHabitValue(record.Action.ID, value)
				}
				if question := sourceboxString(record.Habit.Question); question != "" {
					ui.Text(c, question).FontSize(12)
				}
			} else {
				input := w.habitValueInputs[record.Action.ID]
				ui.TextInput(c, &input).
					Placeholder("今日数值").Width(150)
				w.habitValueInputs[record.Action.ID] = input
				if unit := sourceboxString(record.Habit.Unit); unit != "" {
					ui.Text(c, unit).FontSize(12)
				}
				if ui.PrimaryButton(c, "记录").Clicked() {
					value, err := strconv.ParseFloat(strings.TrimSpace(w.habitValueInputs[record.Action.ID]), 64)
					if err != nil || value < 0 || value > float64(^uint(0)>>1)/1000 {
						w.message = "请输入有效的非负数值。"
						return
					}
					w.saveHabitValue(record.Action.ID, int(value*1000+0.5))
				}
				if hasToday {
					ui.Text(c, fmt.Sprintf("今日已记录：%s", formatHabitValue(current, record.Habit.Unit))).
						FontSize(12)
				}
			}
		})
	})
}

func (w *Workspace) habitRecentStatus(c *ui.Context, record store.SourceboxHabitRecord) {
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		today := time.Now()
		for offset := 4; offset >= 0; offset-- {
			date := today.AddDate(0, 0, -offset)
			value, found := habitValueOnDate(record, date.Format("2006-01-02"))
			label := "—"
			if found {
				if record.Habit.Category == "check" {
					label = "未打卡"
					if value == 1 {
						label = "✓ 已打卡"
					}
				} else {
					label = formatHabitValue(value, record.Habit.Unit)
					if habitValueAchieved(value, record.Habit) {
						label = "✓ " + label
					}
				}
			}
			ui.Column(c).Grow(1).Padding(6).Gap(3).
				Background(ui.RGB(247, 248, 250)).Radius(6).Children(func() {
				ui.Text(c, date.Format("01/02")).FontSize(10)
				ui.Text(c, label).FontSize(11).Bold()
			})
		}
	})
}

func (w *Workspace) openHabitEditor(record *store.SourceboxHabitRecord) {
	if record == nil {
		now := time.Now().Format("2006-01-02 15:04:05")
		one, seven := 1, 7
		w.habitDialogRecord = store.SourceboxHabitRecord{
			Action: store.SourceboxAction{Type: "habit", State: "doing", Start: &now},
			Habit:  store.SourceboxHabit{Category: "check", FreqNum: &one, FreqDen: &seven},
		}
	} else {
		w.habitDialogRecord = *record
	}
	w.habitDialogName = w.habitDialogRecord.Action.Name
	w.habitDialogNote = sourceboxString(w.habitDialogRecord.Habit.Note)
	w.habitDialogCategory = w.habitDialogRecord.Habit.Category
	w.habitDialogQuestion = sourceboxString(w.habitDialogRecord.Habit.Question)
	w.habitDialogUnit = sourceboxString(w.habitDialogRecord.Habit.Unit)
	w.habitDialogFrequencyNum = strconv.Itoa(intValue(w.habitDialogRecord.Habit.FreqNum, 1))
	w.habitDialogFrequencyDen = strconv.Itoa(intValue(w.habitDialogRecord.Habit.FreqDen, 7))
	w.habitDialogTargetValue = strconv.Itoa(intValue(w.habitDialogRecord.Habit.TargetValue, 1))
	w.habitDialogTargetType = sourceboxString(w.habitDialogRecord.Habit.TargetType)
	if w.habitDialogTargetType == "" {
		w.habitDialogTargetType = "AtLeast"
	}
	w.habitDialogOpen = true
}

func (w *Workspace) habitEditorModal(c *ui.Context) {
	persistentModal(c, &w.habitDialogOpen, func() {
		ui.Column(c).Width(680).Background(ui.RGB(255, 255, 255)).Radius(12).Children(func() {
			ui.Scroll(c).Height(700).Children(func() {
				ui.Column(c).FillWidth().Padding(24).Gap(12).Children(func() {
					title := "编辑习惯"
					if w.habitDialogRecord.Action.ID == "" {
						title = "新建习惯"
					}
					ui.Text(c, title).FontSize(20).Bold()
					ui.Text(c, "名称").FontSize(13).Bold()
					ui.TextInput(c, &w.habitDialogName).FillWidth()
					ui.Text(c, "类型").FontSize(13).Bold()
					categoryLabel := "打卡"
					if w.habitDialogCategory == "value" {
						categoryLabel = "数值"
					}
					ui.Select(c, &categoryLabel, []string{"打卡", "数值"}).FillWidth()
					if categoryLabel == "数值" {
						w.habitDialogCategory = "value"
					} else {
						w.habitDialogCategory = "check"
					}
					if w.habitDialogCategory == "check" {
						ui.Text(c, "打卡问题").FontSize(13).Bold()
						ui.TextInput(c, &w.habitDialogQuestion).Placeholder("例如：今天运动了吗？").FillWidth()
					} else {
						ui.Row(c).FillWidth().Gap(10).Children(func() {
							ui.Column(c).Grow(1).Children(func() {
								ui.Text(c, "单位").FontSize(13).Bold()
								ui.TextInput(c, &w.habitDialogUnit).Placeholder("例如：公里").FillWidth()
							})
							ui.Column(c).Grow(1).Children(func() {
								ui.Text(c, "目标值").FontSize(13).Bold()
								ui.TextInput(c, &w.habitDialogTargetValue).FillWidth()
							})
							ui.Column(c).Grow(1).Children(func() {
								ui.Text(c, "目标条件").FontSize(13).Bold()
								targetLabel := "至少"
								if w.habitDialogTargetType == "AtMost" {
									targetLabel = "至多"
								}
								ui.Select(c, &targetLabel, []string{"至少", "至多"}).FillWidth()
								if targetLabel == "至多" {
									w.habitDialogTargetType = "AtMost"
								} else {
									w.habitDialogTargetType = "AtLeast"
								}
							})
						})
					}
					ui.Text(c, "频率（次数 / 周期）").FontSize(13).Bold()
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						ui.TextInput(c, &w.habitDialogFrequencyNum).Placeholder("次数").Width(120)
						ui.Text(c, "/").FontSize(14)
						ui.TextInput(c, &w.habitDialogFrequencyDen).Placeholder("周期天数").Width(120)
					})
					ui.Text(c, "备注").FontSize(13).Bold()
					ui.TextArea(c, &w.habitDialogNote).Height(70).FillWidth()
					if w.habitDialogRecord.Action.ID != "" {
						w.habitHabitStatistics(c, w.habitDialogRecord)
					}
					ui.Row(c).Gap(10).Children(func() {
						if ui.PrimaryButton(c, "保存").Clicked() {
							w.saveHabitEditor()
						}
						if ui.Button(c, "取消").Clicked() {
							w.habitDialogOpen = false
						}
					})
				})
			})
		})
	})
}

func (w *Workspace) habitHabitStatistics(c *ui.Context, record store.SourceboxHabitRecord) {
	ui.Divider(c)
	ui.Text(c, "日历与周期统计").FontSize(16).Bold()
	ui.Select(c, &w.habitStatsPeriod, []string{"周", "月", "年"}).Width(100)
	now := time.Now()
	start := habitPeriodStart(now, w.habitStatsPeriod)
	total, achieved := habitPeriodSummary(record, start, now)
	suffix := "次打卡"
	if record.Habit.Category == "value" {
		suffix = sourceboxString(record.Habit.Unit)
		if suffix == "" {
			suffix = "数值总和"
		}
	}
	ui.Text(c, fmt.Sprintf("本%s：%s / 达成 %d 天", w.habitStatsPeriod,
		formatHabitTotal(total, record.Habit.Unit), achieved)).FontSize(13)
	if record.Habit.Category == "check" {
		ui.Text(c, fmt.Sprintf("达成规则：按 %s 统计", suffix)).FontSize(12)
	}
	ui.Text(c, "最近 14 天").FontSize(13).Bold()
	for offset := 13; offset >= 0; offset-- {
		date := now.AddDate(0, 0, -offset)
		value, found := habitValueOnDate(record, date.Format("2006-01-02"))
		label := "未记录"
		if found {
			label = formatHabitValue(value, record.Habit.Unit)
			if habitValueAchieved(value, record.Habit) {
				label += " · 达成"
			}
		}
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			ui.Text(c, date.Format("2006-01-02")).Width(100).FontSize(11)
			ui.Text(c, label).FontSize(11)
		})
	}
}

func (w *Workspace) saveHabitEditor() {
	frequencyNum, numErr := strconv.Atoi(strings.TrimSpace(w.habitDialogFrequencyNum))
	frequencyDen, denErr := strconv.Atoi(strings.TrimSpace(w.habitDialogFrequencyDen))
	if numErr != nil || denErr != nil || frequencyNum < 1 || frequencyDen < 1 {
		w.message = "频率次数和周期天数必须是正整数。"
		return
	}
	record := w.habitDialogRecord
	record.Action.Name = strings.TrimSpace(w.habitDialogName)
	record.Action.Type = "habit"
	record.Habit.Category = w.habitDialogCategory
	record.Habit.Note = optionalString(w.habitDialogNote)
	record.Habit.FreqNum = &frequencyNum
	record.Habit.FreqDen = &frequencyDen
	if w.habitDialogCategory == "check" {
		record.Habit.Question = optionalString(w.habitDialogQuestion)
		record.Habit.Unit, record.Habit.TargetValue, record.Habit.TargetType = nil, nil, nil
	} else {
		target, err := strconv.Atoi(strings.TrimSpace(w.habitDialogTargetValue))
		if err != nil || target < 0 {
			w.message = "目标值必须是非负整数。"
			return
		}
		record.Habit.Unit = optionalString(w.habitDialogUnit)
		record.Habit.TargetValue = &target
		record.Habit.TargetType = optionalString(w.habitDialogTargetType)
		record.Habit.Question = nil
	}
	if err := w.services.SaveSourceboxHabit(record); err != nil {
		w.message = "保存习惯失败：" + err.Error()
		return
	}
	w.habitDialogOpen = false
	w.habitSearchKey = ""
	w.message = "习惯已保存；前往设置同步到服务端。"
	w.syncAfterSave("习惯")
}

func (w *Workspace) saveHabitValue(actionID string, value int) {
	if err := w.services.SaveSourceboxHabitValue(actionID, value); err != nil {
		w.message = "记录习惯失败：" + err.Error()
		return
	}
	w.habitSearchKey = ""
	w.habitValueInputs[actionID] = ""
	w.message = "今日习惯记录已保存；前往设置同步到服务端。"
	w.syncAfterSave("习惯记录")
}

func habitValueOnDate(record store.SourceboxHabitRecord, date string) (int, bool) {
	for _, checklist := range record.Checklists {
		if checklist.CreateTime != nil && len(*checklist.CreateTime) >= 10 &&
			(*checklist.CreateTime)[:10] == date {
			return checklist.Current, true
		}
	}
	return 0, false
}

func habitValueAchieved(value int, habit store.SourceboxHabit) bool {
	if habit.Category == "check" {
		return value == 1
	}
	if habit.TargetValue == nil {
		return false
	}
	target := intValue(habit.TargetValue, 0) * 1000
	switch sourceboxString(habit.TargetType) {
	case "AtMost":
		return value <= target
	default:
		return value >= target
	}
}

func habitPeriodSummary(record store.SourceboxHabitRecord, start, end time.Time) (float64, int) {
	var total float64
	achieved := 0
	for _, checklist := range record.Checklists {
		if checklist.CreateTime == nil || len(*checklist.CreateTime) < 10 {
			continue
		}
		date, err := time.ParseInLocation("2006-01-02", (*checklist.CreateTime)[:10], time.Local)
		if err != nil || date.Before(start) || date.After(end) {
			continue
		}
		if record.Habit.Category == "check" {
			if checklist.Current == 1 {
				total++
				achieved++
			}
		} else {
			total += float64(checklist.Current) / 1000
			if habitValueAchieved(checklist.Current, record.Habit) {
				achieved++
			}
		}
	}
	return total, achieved
}

func habitPeriodStart(now time.Time, period string) time.Time {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch period {
	case "周":
		offset := (int(day.Weekday()) + 6) % 7
		return day.AddDate(0, 0, -offset)
	case "年":
		return time.Date(day.Year(), time.January, 1, 0, 0, 0, 0, day.Location())
	default:
		return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	}
}

func habitTypeLabel(category string) string {
	if category == "value" {
		return "数值习惯"
	}
	return "打卡习惯"
}

func habitFrequencyLabel(habit store.SourceboxHabit) string {
	return fmt.Sprintf("%d 次 / %d 天", intValue(habit.FreqNum, 1), intValue(habit.FreqDen, 7))
}

func formatHabitValue(value int, unit *string) string {
	formatted := strconv.FormatFloat(float64(value)/1000, 'f', -1, 64)
	if unit != nil && strings.TrimSpace(*unit) != "" {
		return formatted + " " + strings.TrimSpace(*unit)
	}
	return formatted
}

func formatHabitTotal(value float64, unit *string) string {
	formatted := strconv.FormatFloat(value, 'f', -1, 64)
	if unit != nil && strings.TrimSpace(*unit) != "" {
		return formatted + " " + strings.TrimSpace(*unit)
	}
	return formatted
}

func intValue(value *int, fallback int) int {
	if value == nil {
		return fallback
	}
	return *value
}
