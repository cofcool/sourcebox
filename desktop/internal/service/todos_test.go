package service

import (
	"path/filepath"
	"testing"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestCreateAndToggleTodo(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)

	if err := services.CreateTodo("  Buy groceries  ", "  Milk and bread  "); err != nil {
		t.Fatal(err)
	}
	changes, err := db.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Action == nil {
		t.Fatalf("pending todo = %+v", changes)
	}
	created := *changes[0].Action
	if created.Type != "todo" || created.State != "todo" || created.Name != "Buy groceries" ||
		created.Remark == nil || *created.Remark != "Milk and bread" {
		t.Fatalf("unexpected created todo: %+v", created)
	}

	if err := services.SetTodoState(created.ID, "done"); err != nil {
		t.Fatal(err)
	}
	todo, err := db.GetSourceboxAction(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if todo.State != "done" || todo.End == nil || todo.Remark == nil || *todo.Remark != "Milk and bread" {
		t.Fatalf("unexpected completed todo: %+v", todo)
	}

	if err := services.SetTodoState(created.ID, "todo"); err != nil {
		t.Fatal(err)
	}
	todo, err = db.GetSourceboxAction(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if todo.State != "todo" || todo.End != nil || todo.Name != "Buy groceries" {
		t.Fatalf("unexpected reopened todo: %+v", todo)
	}

	if err := db.SaveSourceboxAction(store.SourceboxAction{
		ID: "synced-todo", Name: "Synced", Type: "todo", State: "todo",
		Remark: stringPointer("existing note"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := services.SetTodoState("synced-todo", "done"); err != nil {
		t.Fatal(err)
	}
	todo, err = db.GetSourceboxAction("synced-todo")
	if err != nil {
		t.Fatal(err)
	}
	if todo.State != "done" || todo.Remark == nil || *todo.Remark != "existing note" {
		t.Fatalf("unexpected update to synced todo: %+v", todo)
	}
}

func TestTodoValidation(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)

	if err := services.CreateTodo("  ", "note"); err == nil {
		t.Fatal("expected an empty title to fail")
	}
	if err := services.SetTodoState("missing", "unknown"); err == nil {
		t.Fatal("expected an unsupported todo state to fail")
	}
}

func TestUpdateTodoFieldsAndValidateStartTime(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	services := New(db)
	if err := services.CreateTodo("Original title", "Original note"); err != nil {
		t.Fatal(err)
	}
	changes, err := db.SourceboxPendingChanges()
	if err != nil {
		t.Fatal(err)
	}
	created := changes[len(changes)-1].Action
	createdAt := *created.CreateTime

	if err := services.UpdateTodo(
		created.ID, "Updated title", "Updated note", "doing", "2026-12-01 09:30:00",
	); err != nil {
		t.Fatal(err)
	}
	updated, err := db.GetSourceboxAction(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Updated title" || updated.Remark == nil || *updated.Remark != "Updated note" ||
		updated.State != "doing" || updated.Start == nil || *updated.Start != "2026-12-01 09:30:00" ||
		updated.CreateTime == nil || *updated.CreateTime != createdAt || updated.End != nil {
		t.Fatalf("unexpected edited todo: %+v", updated)
	}
	if err := services.UpdateTodo(created.ID, "Updated title", "", "todo", "not a date"); err == nil {
		t.Fatal("expected invalid start time to fail")
	}
}
