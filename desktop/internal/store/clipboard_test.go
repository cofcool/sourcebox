package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestClipboardHistoryDeduplicatesAndKeepsLatestFifty(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var oldestID string
	for index := 0; index < ClipboardHistoryLimit+5; index++ {
		entry, err := s.SaveClipboardContent(fmt.Sprintf("clipboard-%02d", index))
		if err != nil {
			t.Fatal(err)
		}
		if index == 0 {
			oldestID = entry.ID
		}
	}
	entries, err := s.ListClipboardEntries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != ClipboardHistoryLimit {
		t.Fatalf("clipboard history has %d entries, want %d", len(entries), ClipboardHistoryLimit)
	}
	if entries[0].Content != "clipboard-54" {
		t.Fatalf("latest clipboard entry = %+v", entries[0])
	}
	for _, entry := range entries {
		if entry.ID == oldestID {
			t.Fatal("clipboard history did not evict its oldest entry")
		}
	}

	original, err := s.SaveClipboardContent("clipboard-54")
	if err != nil {
		t.Fatal(err)
	}
	entries, err = s.ListClipboardEntries()
	if err != nil || len(entries) != ClipboardHistoryLimit {
		t.Fatalf("clipboard history count = %d, error = %v", len(entries), err)
	}
	if entries[0].ID != original.ID {
		t.Fatalf("duplicate clipboard save: latest=%+v, count=%d, error=%v", entries[0], len(entries), err)
	}
}

func TestUpdateClipboardEntryChangesContentIDAndClearRemovesHistory(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	original, err := s.SaveClipboardContent("before")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.UpdateClipboardEntry(original.ID, "after")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID == original.ID || updated.ID != ClipboardEntryID("after") {
		t.Fatalf("updated clipboard ID = %q, original = %q", updated.ID, original.ID)
	}
	if err := s.ClearClipboardHistory(); err != nil {
		t.Fatal(err)
	}
	entries, err := s.ListClipboardEntries()
	if err != nil || len(entries) != 0 {
		t.Fatalf("clipboard entries after clear = %+v, error = %v", entries, err)
	}
}

func TestDeleteClipboardEntry(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	entry, err := s.SaveClipboardContent("remove me")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteClipboardEntry(entry.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteClipboardEntry(entry.ID); err == nil {
		t.Fatal("expected deleting a missing clipboard entry to fail")
	}
	entries, err := s.ListClipboardEntries()
	if err != nil || len(entries) != 0 {
		t.Fatalf("entries after deleting item = %+v, error = %v", entries, err)
	}
}
