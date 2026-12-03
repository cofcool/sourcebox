package desktop

import (
	"testing"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestFilterBookRecords(t *testing.T) {
	books := []store.SourceboxActionSummary{
		{ID: "ebook-1", Name: "The Hobbit", Type: "book", Category: "ebook"},
		{ID: "comic-1", Name: "Naruto", Type: "book", Category: "comic"},
		{ID: "record-1", Name: "The Hobbit notes", Type: "record", Category: "ebook"},
	}

	got := filterBookRecords(books, "HOBBIT", "ebook")
	if len(got) != 1 || got[0].ID != "ebook-1" {
		t.Fatalf("filtered books = %+v", got)
	}
}
