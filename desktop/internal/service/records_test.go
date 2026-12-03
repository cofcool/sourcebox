package service

import (
	"path/filepath"
	"testing"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestSaveRecordAndRecordDetails(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)

	action := store.SourceboxAction{
		Name: "  Project plan  ", State: "doing",
		Category: stringPointer("work"), Labels: stringPointer("planning, urgent, planning"),
		Remark: stringPointer("  First draft  "), Start: stringPointer("2026-12-01 09:30:00"),
	}
	if err := services.SaveRecord(action, "1.5"); err != nil {
		t.Fatal(err)
	}
	pending, err := db.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].Action == nil {
		t.Fatalf("pending record = %+v", pending)
	}
	created := *pending[0].Action
	if created.Type != "record" || created.Name != "Project plan" || created.State != "doing" ||
		created.Category == nil || *created.Category != "work" ||
		created.Labels == nil || *created.Labels != "planning,urgent" ||
		created.Remark == nil || *created.Remark != "First draft" ||
		created.Duration == nil || *created.Duration != 5400 {
		t.Fatalf("unexpected saved record: %+v", created)
	}

	created.State = "done"
	created.End = stringPointer("2026-12-01 11:00:00")
	if err := services.SaveRecord(created, "2"); err != nil {
		t.Fatal(err)
	}
	updated, err := services.GetRecord(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.State != "done" || updated.Duration == nil || *updated.Duration != 7200 ||
		updated.End == nil || *updated.End != "2026-12-01 11:00:00" {
		t.Fatalf("unexpected updated record: %+v", updated)
	}

	if err := services.AddRecordComment(created.ID, "  checkpoint  "); err != nil {
		t.Fatal(err)
	}
	if err := services.SaveRecordChecklist(store.SourceboxChecklist{
		ActionID: created.ID, Content: "Review", First: 0, Last: 3, Current: 1,
	}); err != nil {
		t.Fatal(err)
	}
	comments, err := services.RecordComments(created.ID)
	if err != nil || len(comments) != 1 || comments[0].Content != "checkpoint" {
		t.Fatalf("record comments = %+v, error = %v", comments, err)
	}
	checklists, err := services.RecordChecklists(created.ID)
	if err != nil || len(checklists) != 1 || checklists[0].Content != "Review" || checklists[0].Current != 1 {
		t.Fatalf("record checklists = %+v, error = %v", checklists, err)
	}
	pending, err = db.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 4 || pending[2].Comment == nil || pending[3].Checklist == nil {
		t.Fatalf("record detail pending changes = %+v", pending)
	}
}

func TestSaveRecordRejectsInvalidFields(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)

	for _, test := range []struct {
		name     string
		action   store.SourceboxAction
		duration string
	}{
		{name: "empty title", action: store.SourceboxAction{Name: " "}},
		{name: "unsupported state", action: store.SourceboxAction{Name: "Task", State: "unknown"}},
		{name: "invalid date", action: store.SourceboxAction{Name: "Task", Start: stringPointer("not a date")}},
		{name: "invalid duration", action: store.SourceboxAction{Name: "Task"}, duration: "-1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := services.SaveRecord(test.action, test.duration); err == nil {
				t.Fatal("expected invalid record to be rejected")
			}
		})
	}
}
