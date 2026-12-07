package desktop

import (
	"testing"
	"time"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestHabitValueAchievedHonorsCheckAndValueTargets(t *testing.T) {
	tests := []struct {
		name  string
		value int
		habit store.SourceboxHabit
		want  bool
	}{
		{name: "check completed", value: 1, habit: store.SourceboxHabit{Category: "check"}, want: true},
		{name: "check incomplete", value: 0, habit: store.SourceboxHabit{Category: "check"}, want: false},
		{
			name: "at least target", value: 3000,
			habit: store.SourceboxHabit{Category: "value", TargetValue: intPointer(3), TargetType: stringPointer("AtLeast")},
			want:  true,
		},
		{
			name: "below at least target", value: 2999,
			habit: store.SourceboxHabit{Category: "value", TargetValue: intPointer(3), TargetType: stringPointer("AtLeast")},
			want:  false,
		},
		{
			name: "at most target", value: 3000,
			habit: store.SourceboxHabit{Category: "value", TargetValue: intPointer(3), TargetType: stringPointer("AtMost")},
			want:  true,
		},
		{
			name: "above at most target", value: 3001,
			habit: store.SourceboxHabit{Category: "value", TargetValue: intPointer(3), TargetType: stringPointer("AtMost")},
			want:  false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := habitValueAchieved(test.value, test.habit); got != test.want {
				t.Fatalf("habitValueAchieved() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestHabitPeriodSummaryExcludesDatesOutsidePeriod(t *testing.T) {
	now := time.Date(2025, time.April, 15, 12, 0, 0, 0, time.Local)
	record := store.SourceboxHabitRecord{
		Habit: store.SourceboxHabit{Category: "value", TargetValue: intPointer(2), TargetType: stringPointer("AtLeast")},
		Checklists: []store.SourceboxChecklist{
			{Current: 2500, CreateTime: stringPointer("2025-04-03 10:00:00")},
			{Current: 1000, CreateTime: stringPointer("2025-04-14 10:00:00")},
			{Current: 3000, CreateTime: stringPointer("2025-05-01 10:00:00")},
		},
	}
	start := habitPeriodStart(now, "月")
	total, achieved := habitPeriodSummary(record, start, now)
	if total != 3.5 || achieved != 1 {
		t.Fatalf("monthly habit summary = (%v, %d), want (3.5, 1)", total, achieved)
	}
}

func TestHabitPeriodStartUsesMondayAndCalendarBoundaries(t *testing.T) {
	now := time.Date(2025, time.April, 16, 12, 0, 0, 0, time.Local)
	tests := []struct {
		period string
		want   time.Time
	}{
		{"周", time.Date(2025, time.April, 14, 0, 0, 0, 0, time.Local)},
		{"月", time.Date(2025, time.April, 1, 0, 0, 0, 0, time.Local)},
		{"年", time.Date(2025, time.January, 1, 0, 0, 0, 0, time.Local)},
	}
	for _, test := range tests {
		if got := habitPeriodStart(now, test.period); !got.Equal(test.want) {
			t.Errorf("habitPeriodStart(%q) = %s, want %s", test.period, got, test.want)
		}
	}
}

func intPointer(value int) *int          { return &value }
func stringPointer(value string) *string { return &value }
