package app

import "testing"

func TestAboutUsesBuildMetadata(t *testing.T) {
	oldBuildDate, oldCommitID := BuildDate, CommitID
	BuildDate, CommitID = "2026120310", "abcdefghi"
	defer func() {
		BuildDate, CommitID = oldBuildDate, oldCommitID
	}()

	if got, want := About(), "CofCool@TheSourceBox 2026120310(abcdefg)"; got != want {
		t.Fatalf("About() = %q, want %q", got, want)
	}
}
