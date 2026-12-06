package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func TestPlainTextDocumentRoundTripsWithoutMarkdownParsing(t *testing.T) {
	const source = "# heading\n\n- literal text\n"
	doc := parseTextDocument("notes.txt", source)
	if got := serializeTextDocument(doc, "notes.txt"); got != source {
		t.Fatalf("plain text round trip = %q, want %q", got, source)
	}
}

func TestMarkdownDocumentKeepsFormattingWhenSerialized(t *testing.T) {
	doc := parseTextDocument("notes.md", "# heading\n\n**bold**")
	if got := serializeTextDocument(doc, "notes.md"); got != "# heading\n\n**bold**" {
		t.Fatalf("Markdown round trip = %q", got)
	}
}

func TestTextEditorDiffTracksUnsavedChanges(t *testing.T) {
	s := textEditorState{
		path:         "notes.txt",
		doc:          richtext.NewDocument(parseTextDocument("notes.txt", "before")),
		savedVersion: 1,
		savedContent: "before",
	}
	s.syncDiff()
	s.doc.SetText(parseTextDocument("notes.txt", "after"))
	s.syncDiff()
	if got := s.diff.New.String(); got != "after" {
		t.Fatalf("diff new buffer = %q", got)
	}
	if got := s.diff.Old.String(); got != "before" {
		t.Fatalf("diff old buffer = %q", got)
	}
	if !s.isDirty() {
		t.Fatal("document should be dirty after editing")
	}
	s.savedContent = serializeTextDocument(s.doc.Text(), s.path)
	s.savedVersion = s.doc.Version()
	s.syncDiff()
	if s.isDirty() || s.diff.Old.String() != s.diff.New.String() {
		t.Fatal("saved document should have an empty diff")
	}
}
