package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestSearchSourceboxActionsFiltersInSQL(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	created := "2026-12-08 12:00:00"
	start := "2026-12-07 08:00:00"
	end := "2026-12-08 09:00:00"
	category, labels, remark := "health", "run, outdoors", "daily training"
	actions := []SourceboxExport{
		{Record: SourceboxAction{
			ID: "match", Name: "Morning 100% run", Type: "record", State: "doing",
			Category: &category, Labels: &labels, Remark: &remark, Start: &start, End: &end, CreateTime: &created,
		}},
		{Record: SourceboxAction{
			ID: "wrong-state", Name: "Morning 100% run", Type: "record", State: "done",
			Category: &category, Labels: &labels, Start: &start,
		}},
		{Record: SourceboxAction{
			ID: "wrong-type", Name: "Morning 100% run", Type: "todo", State: "doing",
			Category: &category, Labels: &labels, Start: &start,
		}},
		{Record: SourceboxAction{ID: "timer", Name: "Timer", Type: "timer", State: "doing", Start: &start}},
		{Record: SourceboxAction{ID: "habit", Name: "Habit", Type: "habit", State: "doing", Start: &start}},
	}
	if err := s.SaveSourceboxSnapshot(SourceboxSnapshot{Actions: actions}); err != nil {
		t.Fatal(err)
	}

	got, total, err := s.SearchSourceboxActions(SourceboxActionSearchFilters{
		Type: "record", Category: "health", State: "doing",
		StartFrom: "2026-12-07", StartTo: "2026-12-07",
		EndFrom: "2026-12-08", EndTo: "2026-12-08", Query: "#outdoor",
	}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(got) != 1 || got[0].ID != "match" {
		t.Fatalf("filtered action results = %+v (total %d), want only match", got, total)
	}

	got, total, err = s.SearchSourceboxActions(SourceboxActionSearchFilters{
		Query: "100%", ExcludeTimerHabit: true,
	}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(got) != 3 {
		t.Fatalf("literal LIKE search results = %+v (total %d), want three matching names", got, total)
	}

	got, total, err = s.SearchSourceboxActions(SourceboxActionSearchFilters{
		Type: "record", Query: "daily", SearchAllTextFields: true,
	}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || got[0].ID != "match" {
		t.Fatalf("task text search results = %+v (total %d), want match by remark", got, total)
	}

	got, _, err = s.SearchSourceboxActions(SourceboxActionSearchFilters{
		ExcludeTimerHabit: true, SortField: "start",
	}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range got {
		if action.Type == "timer" || action.Type == "habit" {
			t.Fatalf("global search included internal action type %q", action.Type)
		}
	}
}

func TestSearchSourceboxActionsIncludesPendingActionsAndSQLRecommendationFilters(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for i := 0; i < 12; i++ {
		action := SourceboxAction{
			ID: fmt.Sprintf("doing-%02d", i), Name: "Task", Type: "record", State: "doing",
		}
		if err := s.SaveSourceboxAction(action); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnqueueSourceboxActionSave(SourceboxAction{
		ID: "pending-todo", Name: "Pending", Type: "todo", State: "todo",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSourceboxRecommendation(SourceboxRecommendation{
		ID: "recommend-1", DataID: "doing-03", Table: "action_record",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSourceboxRecommendation(SourceboxRecommendation{
		ID: "recommend-2", DataID: "doing-04", Table: "other_table",
	}); err != nil {
		t.Fatal(err)
	}

	randomSample, total, err := s.SearchSourceboxActions(SourceboxActionSearchFilters{
		Type: "record", State: "doing", RandomOrder: true,
	}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 12 || len(randomSample) != 10 {
		t.Fatalf("random sample size/total = %d/%d, want 10/12", len(randomSample), total)
	}
	seen := make(map[string]bool, len(randomSample))
	for _, action := range randomSample {
		if seen[action.ID] || action.Type != "record" || action.State != "doing" {
			t.Fatalf("invalid random result: %+v", action)
		}
		seen[action.ID] = true
	}

	recommended, total, err := s.SearchSourceboxActions(SourceboxActionSearchFilters{
		RecommendedTable: "action_record",
	}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(recommended) != 1 || recommended[0].ID != "doing-03" {
		t.Fatalf("recommended actions = %+v (total %d), want doing-03 only", recommended, total)
	}

	pending, total, err := s.SearchSourceboxActions(SourceboxActionSearchFilters{Type: "todo"}, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(pending) != 1 || pending[0].ID != "pending-todo" {
		t.Fatalf("pending action search results = %+v (total %d)", pending, total)
	}
}

func TestSearchSourceboxCommandsFiltersAndUsesRecommendationTable(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for i := 0; i < 501; i++ {
		id := fmt.Sprintf("command-%03d", i)
		command := SourceboxCommand{ID: &id, Cmd: "ordinary"}
		if i == 2 {
			command.Cmd = "Needle command"
			command.Alias = stringPointer("Alias")
		}
		if i == 3 {
			command.Cmd = "another needle"
		}
		if err := s.SaveSourceboxCommand(command); err != nil {
			t.Fatal(err)
		}
	}
	defaultList, err := s.SearchSourceboxCommands("", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(defaultList) != 500 {
		t.Fatalf("default command list has %d rows, want 500", len(defaultList))
	}
	matches, err := s.SearchSourceboxCommands("NEEDLE", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 {
		t.Fatalf("command SQL search returned %d rows, want 2", len(matches))
	}
	if err := s.SetSourceboxCommandRecommended("command-002", true); err != nil {
		t.Fatal(err)
	}
	recommended, err := s.SearchSourceboxCommands("needle", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(recommended) != 1 || *recommended[0].ID != "command-002" {
		t.Fatalf("recommended command search = %+v, want command-002", recommended)
	}
}

func TestListSourceboxTimerDailyStatisticsMatchesAndroidGrouping(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ruleRemark := "work:25;break:5"
	invalidRemark := "work:0;break:5"
	snapshot := SourceboxSnapshot{Actions: []SourceboxExport{
		{Record: SourceboxAction{ID: "timer-rule", Name: "Focus", Type: "timer", Remark: &ruleRemark},
			Checklists: []SourceboxChecklist{
				{ID: "work-1", ActionID: "timer-rule", Content: "work", Current: 25, CreateTime: stringPointer("2026-12-07 08:00:00")},
				{ID: "work-2", ActionID: "timer-rule", Content: "work", Current: 15, CreateTime: stringPointer("2026-12-07 09:00:00")},
				{ID: "break-1", ActionID: "timer-rule", Content: "break", Current: 10, CreateTime: stringPointer("2026-12-07 09:30:00")},
				{ID: "work-old", ActionID: "timer-rule", Content: "work", Current: 20, CreateTime: stringPointer("2026-12-06 08:00:00")},
				{ID: "other", ActionID: "timer-rule", Content: "other", Current: 100, CreateTime: stringPointer("2026-12-07 10:00:00")},
				{ID: "invalid-checklist", ActionID: "invalid-rule", Content: "work", Current: 60, CreateTime: stringPointer("2026-12-07 11:00:00")},
			}},
		{Record: SourceboxAction{ID: "invalid-rule", Name: "Other", Type: "timer", Remark: &invalidRemark}},
		{Record: SourceboxAction{ID: "not-a-rule", Name: "Action", Type: "record", Remark: &ruleRemark}},
	}}
	if err := s.SaveSourceboxSnapshot(snapshot); err != nil {
		t.Fatal(err)
	}

	statistics, err := s.ListSourceboxTimerDailyStatistics("timer-rule")
	if err != nil {
		t.Fatal(err)
	}
	if len(statistics) != 2 {
		t.Fatalf("daily statistics = %+v, want two dates", statistics)
	}
	if statistics[0].Date != "2026-12-07" || statistics[0].WorkMinutes != 40 ||
		statistics[0].BreakMinutes != 10 {
		t.Fatalf("today statistics = %+v", statistics[0])
	}
	if statistics[1].Date != "2026-12-06" || statistics[1].WorkMinutes != 20 ||
		statistics[1].BreakMinutes != 0 {
		t.Fatalf("previous-day statistics = %+v", statistics[1])
	}
	for _, invalidID := range []string{"invalid-rule", "not-a-rule", "missing"} {
		invalidStats, err := s.ListSourceboxTimerDailyStatistics(invalidID)
		if err != nil {
			t.Fatal(err)
		}
		if len(invalidStats) != 0 {
			t.Errorf("statistics for %q = %+v, want none", invalidID, invalidStats)
		}
	}
}
