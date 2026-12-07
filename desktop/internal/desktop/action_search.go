package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/example/thesourcebox-desktop/internal/store"
)

type actionSearchFilters struct {
	Type          string
	Category      string
	State         string
	StartFrom     string
	StartTo       string
	EndFrom       string
	EndTo         string
	Query         string
	SortField     string
	SortAscending bool
}

type actionSearchDateFilter struct {
	Value   string
	Date    time.Time
	Enabled bool
}

func (w *Workspace) actionSearchPage(c *ui.Context) {
	if w.actionSearchSortField == "" {
		w.actionSearchSortField = "start"
	}
	if !w.hasActionSearchCriteria() && w.actionSearchHasSearched {
		w.actionSearchResults = nil
		w.actionSearchHasSearched = false
	}

	w.panel(c, "搜索条件", "支持按类型、分类、状态、起止日期、名称或 #标签筛选。", func() {
		typeLabel := actionSearchTypeLabel(w.actionSearchType)
		typeOptions := []string{"全部类型", "任务", "待办", "书籍"}
		if ui.Select(c, &typeLabel, typeOptions).FillWidth().Changed() {
			w.actionSearchType = actionSearchTypeCode(typeLabel)
			w.actionSearchCategory = ""
			w.actionSearchState = ""
			w.actionSearchOptionsLoaded = false
		}

		if !w.actionSearchOptionsLoaded {
			categories, err := w.services.ListSourceboxActionSearchOptions(w.actionSearchType, "category")
			if err != nil {
				w.actionSearchError = "读取搜索分类失败：" + err.Error()
				w.actionSearchCategories = nil
			} else {
				w.actionSearchCategories = categories
			}
			states, err := w.services.ListSourceboxActionSearchOptions(w.actionSearchType, "state")
			if err != nil {
				w.actionSearchError = "读取搜索状态失败：" + err.Error()
				w.actionSearchStates = nil
			} else {
				w.actionSearchStates = states
			}
			w.actionSearchOptionsLoaded = true
		}
		categories := w.actionSearchCategories
		categoryOptions := append([]string{"全部分类"}, categories...)
		categoryLabel := w.actionSearchCategory
		if categoryLabel == "" {
			categoryLabel = "全部分类"
		}

		states := w.actionSearchStates
		stateLabels := make([]string, 0, len(states)+1)
		stateLabels = append(stateLabels, "全部状态")
		for _, state := range states {
			stateLabels = append(stateLabels, actionSearchStateLabel(state))
		}
		selectedState := "全部状态"
		if w.actionSearchState != "" {
			selectedState = actionSearchStateLabel(w.actionSearchState)
		}
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			if ui.Select(c, &categoryLabel, categoryOptions).Grow(1).Changed() {
				if categoryLabel == "全部分类" {
					w.actionSearchCategory = ""
				} else {
					w.actionSearchCategory = categoryLabel
				}
			}
			if ui.Select(c, &selectedState, stateLabels).Grow(1).Changed() {
				w.actionSearchState = ""
				for _, state := range states {
					if actionSearchStateLabel(state) == selectedState {
						w.actionSearchState = state
						break
					}
				}
			}
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			sortField := "开始时间"
			if w.actionSearchSortField == "createTime" {
				sortField = "创建时间"
			}
			if ui.Select(c, &sortField, []string{"开始时间", "创建时间"}).Grow(1).Changed() {
				if sortField == "创建时间" {
					w.actionSearchSortField = "createTime"
				} else {
					w.actionSearchSortField = "start"
				}
				if w.hasActionSearchCriteria() {
					w.runActionSearch()
				}
			}
			sortOrder := "倒序"
			if w.actionSearchAscending {
				sortOrder = "正序"
			}
			if ui.Select(c, &sortOrder, []string{"正序", "倒序"}).Grow(1).Changed() {
				w.actionSearchAscending = sortOrder == "正序"
				if w.hasActionSearchCriteria() {
					w.runActionSearch()
				}
			}
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			w.actionSearchDateField(c, "开始时间从", &w.actionSearchStartFrom)
			w.actionSearchDateField(c, "开始时间至", &w.actionSearchStartTo)
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			w.actionSearchDateField(c, "结束时间从", &w.actionSearchEndFrom)
			w.actionSearchDateField(c, "结束时间至", &w.actionSearchEndTo)
		})
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &w.actionSearchQuery).
				Placeholder("输入名称或 #标签").FillWidth()
			if ui.PrimaryButton(c, "搜索").Disabled(!w.hasActionSearchCriteria()).Clicked() {
				w.runActionSearch()
			}
		})
		if w.actionSearchError != "" {
			ui.Text(c, w.actionSearchError).FontSize(12)
		}
	})

	w.panel(c, "搜索结果", fmt.Sprintf("共 %d 条", len(w.actionSearchResults)), func() {
		if len(w.actionSearchResults) == 0 {
			message := "设置筛选条件后点击搜索。"
			if w.actionSearchHasSearched {
				message = "没有匹配的行动。"
			}
			if w.actionSearchError != "" {
				message = "搜索未完成。"
			}
			ui.Text(c, message).FontSize(13)
			return
		}
		for _, action := range w.actionSearchResults {
			w.actionSearchResultCard(c, action)
		}
	})
}

func (w *Workspace) actionSearchDateField(c *ui.Context, label string, filter *actionSearchDateFilter) {
	ui.Column(c).Grow(1).Gap(4).Children(func() {
		ui.Text(c, label).FontSize(12)
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			if filter.Enabled {
				if ui.DateInput(c, &filter.Date).FillWidth().Changed() {
					filter.Value = filter.Date.Format("2006-01-02")
				}
				if ui.Button(c, "清除").Clicked() {
					filter.Value = ""
					filter.Enabled = false
				}
			} else if ui.Button(c, "不限").Clicked() {
				filter.Date = time.Now()
				filter.Value = filter.Date.Format("2006-01-02")
				filter.Enabled = true
			}
		})
	})
}

func (w *Workspace) hasActionSearchCriteria() bool {
	return w.actionSearchType != "" || w.actionSearchCategory != "" || w.actionSearchState != "" ||
		w.actionSearchStartFrom.Value != "" || w.actionSearchStartTo.Value != "" ||
		w.actionSearchEndFrom.Value != "" || w.actionSearchEndTo.Value != "" ||
		strings.TrimSpace(w.actionSearchQuery) != ""
}

func (w *Workspace) runActionSearch() {
	filters := actionSearchFilters{
		Type:          w.actionSearchType,
		Category:      w.actionSearchCategory,
		State:         w.actionSearchState,
		StartFrom:     w.actionSearchStartFrom.Value,
		StartTo:       w.actionSearchStartTo.Value,
		EndFrom:       w.actionSearchEndFrom.Value,
		EndTo:         w.actionSearchEndTo.Value,
		Query:         w.actionSearchQuery,
		SortField:     w.actionSearchSortField,
		SortAscending: w.actionSearchAscending,
	}
	for _, date := range []string{
		filters.StartFrom, filters.StartTo, filters.EndFrom, filters.EndTo,
	} {
		if date == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", date); err != nil {
			w.actionSearchError = "日期格式必须为 YYYY-MM-DD。"
			w.actionSearchResults = nil
			return
		}
	}
	results, _, err := w.services.SearchSourceboxActions(store.SourceboxActionSearchFilters{
		Type: filters.Type, Category: filters.Category, State: filters.State,
		StartFrom: filters.StartFrom, StartTo: filters.StartTo, EndFrom: filters.EndFrom, EndTo: filters.EndTo,
		Query: filters.Query, ExcludeTimerHabit: filters.Type == "",
		SortField: filters.SortField, SortAscending: filters.SortAscending,
	}, 0, 0)
	if err != nil {
		w.actionSearchError = "搜索失败：" + err.Error()
		w.actionSearchResults = nil
		return
	}
	w.actionSearchError = ""
	w.actionSearchResults = results
	w.actionSearchHasSearched = true
}

func actionSearchTypeLabel(actionType string) string {
	switch actionType {
	case "":
		return "全部类型"
	case "record":
		return "任务"
	case "todo":
		return "待办"
	case "book":
		return "书籍"
	default:
		return actionType
	}
}

func actionSearchTypeCode(label string) string {
	switch label {
	case "任务":
		return "record"
	case "待办":
		return "todo"
	case "书籍":
		return "book"
	default:
		return ""
	}
}

func actionSearchStateLabel(state string) string {
	switch state {
	case "todo":
		return "待办"
	case "doing":
		return "进行中"
	case "done":
		return "已完成"
	case "cancel":
		return "已取消"
	default:
		return state
	}
}

func (w *Workspace) actionSearchResultCard(c *ui.Context, action store.SourceboxActionSummary) {
	card := ui.Column(c).FillWidth().Padding(12).Gap(6).
		Border(1, ui.RGB(225, 228, 235)).Radius(8)
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			if w.isRecommendedAction(action.ID) {
				ui.Text(c, "★").FontSize(15)
			}
			ui.Text(c, action.Name).Bold().Grow(1)
			ui.Text(c, actionSearchTypeLabel(action.Type)).FontSize(12)
			ui.Text(c, actionSearchStateLabel(action.State)).FontSize(12)
		})
		if action.Remark != "" {
			ui.Text(c, action.Remark).FontSize(12)
		}
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			if action.Category != "" {
				ui.Text(c, action.Category).FontSize(11)
			}
			if action.Labels != "" {
				ui.Text(c, formatRecordLabels(action.Labels)).FontSize(11)
			}
			if action.Start != "" {
				ui.Text(c, "开始："+action.Start).FontSize(11)
			}
			if action.End != "" {
				ui.Text(c, "结束："+action.End).FontSize(11)
			}
		})
	})
	switch action.Type {
	case "todo", "record", "book":
		if card.Clicked() {
			switch action.Type {
			case "todo":
				w.openTodoEditor(action.ID)
			case "record":
				w.openRecordEditor(action.ID)
			case "book":
				selected := action
				w.selectedBook = &selected
				w.bookDetailOpen = true
			}
		}
	}
}
