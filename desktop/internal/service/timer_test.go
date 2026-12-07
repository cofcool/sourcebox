package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestSaveTimerRuleAndPhaseThroughBackend(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/action":
			if r.Method != http.MethodPost {
				t.Errorf("timer rule method = %s", r.Method)
			}
			var action store.SourceboxAction
			if err := json.NewDecoder(r.Body).Decode(&action); err != nil {
				t.Errorf("decode timer rule: %v", err)
				http.Error(w, "invalid timer rule", http.StatusBadRequest)
				return
			}
			if action.Type != "timer" || action.Remark == nil || *action.Remark != "work:25;break:5" {
				t.Errorf("unexpected timer rule: %+v", action)
			}
			_ = json.NewEncoder(w).Encode(action)
		case "/action/checklist/rule-1":
			if r.Method != http.MethodPost {
				t.Errorf("timer phase method = %s", r.Method)
			}
			var checklist store.SourceboxChecklist
			if err := json.NewDecoder(r.Body).Decode(&checklist); err != nil {
				t.Errorf("decode timer phase: %v", err)
				http.Error(w, "invalid timer phase", http.StatusBadRequest)
				return
			}
			if checklist.ActionID != "rule-1" || checklist.Content != "work" ||
				checklist.Last != 25 || checklist.Current != 25 {
				t.Errorf("unexpected timer phase: %+v", checklist)
			}
			_ = json.NewEncoder(w).Encode(checklist)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)
	if err := services.SetBackendURL(server.URL); err != nil {
		t.Fatal(err)
	}
	action, err := services.SaveTimerRule("rule-1", "Focus", 25, 5)
	if err != nil {
		t.Fatal(err)
	}
	if action.ID != "rule-1" {
		t.Fatalf("saved timer rule ID = %q", action.ID)
	}
	if err := services.SaveTimerPhase(action.ID, "work", 25*time.Minute, 25); err != nil {
		t.Fatal(err)
	}
	counts, err := db.SourceboxCounts()
	if err != nil {
		t.Fatal(err)
	}
	if counts.Actions != 1 || counts.Checklists != 1 {
		t.Fatalf("timer rule and phase were not cached: %+v", counts)
	}
}

func TestSaveTimerRuleAndPhaseLocallyWhenOffline(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)
	action, err := services.SaveTimerRule("", "Local focus", 40, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := services.SaveTimerPhase(action.ID, "break", 2*time.Minute, 5); err != nil {
		t.Fatal(err)
	}
	workMinutes, breakMinutes, err := services.TimerSettings()
	if err != nil {
		t.Fatal(err)
	}
	if workMinutes != 40 || breakMinutes != 5 {
		t.Fatalf("unexpected saved timer settings: %d / %d", workMinutes, breakMinutes)
	}
	counts, err := db.SourceboxCounts()
	if err != nil {
		t.Fatal(err)
	}
	if counts.Actions != 1 || counts.Checklists != 1 {
		t.Fatalf("timer rule and phase were not saved locally: %+v", counts)
	}
	statistics, err := services.TimerDailyStatistics(action.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(statistics) != 1 || statistics[0].BreakMinutes != 2 || statistics[0].WorkMinutes != 0 {
		t.Fatalf("timer daily statistics = %+v, want 2 break minutes today", statistics)
	}
}

func TestSaveTimerRuleRejectsInvalidDurations(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)
	if _, err := services.SaveTimerRule("", "Focus", 0, 5); err == nil {
		t.Fatal("expected invalid work duration to fail")
	}
	if _, err := services.SaveTimerRule("", " ", 25, 5); err == nil {
		t.Fatal("expected empty timer rule name to fail")
	}
}
