package desktop

import (
	"testing"
	"time"
)

func TestParseTimerRule(t *testing.T) {
	tests := []struct {
		name        string
		remark      string
		work, pause int
		ok          bool
	}{
		{name: "Android format", remark: "work:25;break:5", work: 25, pause: 5, ok: true},
		{name: "whitespace", remark: " work:40 ; break:10 ", work: 40, pause: 10, ok: true},
		{name: "out of range", remark: "work:241;break:5"},
		{name: "missing break", remark: "work:25"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			work, pause, ok := parseTimerRule(tt.remark)
			if work != tt.work || pause != tt.pause || ok != tt.ok {
				t.Fatalf("parseTimerRule(%q) = %d, %d, %t", tt.remark, work, pause, ok)
			}
		})
	}
}

func TestFormatTimerRemainingRoundsUp(t *testing.T) {
	if got := formatTimerRemaining(1500 * time.Millisecond); got != "00:02" {
		t.Fatalf("formatTimerRemaining(1.5s) = %q, want 00:02", got)
	}

	if got := formatTimerRemaining(0); got != "00:00" {
		t.Fatalf("formatTimerRemaining(0) = %q, want 00:00", got)
	}
}

func TestFormatTimerMinutesMatchesAndroidDisplay(t *testing.T) {
	tests := []struct {
		minutes int64
		want    string
	}{
		{minutes: 0, want: "0 分钟"},
		{minutes: 45, want: "45 分钟"},
		{minutes: 60, want: "1小时0分钟"},
		{minutes: 125, want: "2小时5分钟"},
	}
	for _, tt := range tests {
		if got := formatTimerMinutes(tt.minutes); got != tt.want {
			t.Errorf("formatTimerMinutes(%d) = %q, want %q", tt.minutes, got, tt.want)
		}
	}
}

func TestDismissRestOverlayWaitsUntilBreakCompleted(t *testing.T) {
	workspace := &Workspace{
		timerWorkMinutes:    25,
		timerRemaining:      2 * time.Minute,
		timerBreakCompleted: false,
	}

	workspace.dismissRestOverlay()
	if workspace.timerBreakCompleted || workspace.timerRemaining != 2*time.Minute {
		t.Fatalf("dismissed before break completed: completed=%t remaining=%s",
			workspace.timerBreakCompleted, workspace.timerRemaining)
	}

	workspace.timerBreakCompleted = true
	workspace.dismissRestOverlay()
	if workspace.timerBreakCompleted {
		t.Fatal("break-completed state was not cleared after dismissal")
	}
	if want := 25 * time.Minute; workspace.timerRemaining != want {
		t.Fatalf("timer remaining after dismissal = %s, want %s", workspace.timerRemaining, want)
	}
	if workspace.timerRunning {
		t.Fatal("dismissing the rest overlay must not automatically start another work phase")
	}
}
