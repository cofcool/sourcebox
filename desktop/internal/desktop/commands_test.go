package desktop

import (
	"fmt"
	"testing"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestFilterSourceboxCommandsShows500ByDefaultAndAllMatchesWhenSearching(t *testing.T) {
	commands := make([]store.SourceboxCommand, 501)
	for i := range commands {
		commands[i] = store.SourceboxCommand{Cmd: fmt.Sprintf("command-%03d", i)}
	}

	defaultList := filterSourceboxCommands(commands, "")
	if len(defaultList) != 500 {
		t.Fatalf("default list contains %d commands, want 500", len(defaultList))
	}

	searchResults := filterSourceboxCommands(commands, "command-")
	if len(searchResults) != len(commands) {
		t.Fatalf("search returned %d commands, want all %d", len(searchResults), len(commands))
	}
}
