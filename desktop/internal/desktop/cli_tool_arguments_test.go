package desktop

import (
	"encoding/json"
	"testing"

	"github.com/example/thesourcebox-desktop/internal/service"
)

func TestCLISelectedPathValue(t *testing.T) {
	tests := []struct {
		name  string
		paths []string
		want  string
	}{
		{name: "one file", paths: []string{"/tmp/a.txt"}, want: "/tmp/a.txt"},
		{name: "multiple files", paths: []string{"/tmp/a.txt", "/tmp/b.txt"}, want: "/tmp/a.txt,/tmp/b.txt"},
		{name: "cancelled selection", paths: nil, want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := cliSelectedPathValue(test.paths); got != test.want {
				t.Errorf("cliSelectedPathValue(%v) = %q, want %q", test.paths, got, test.want)
			}
		})
	}
}
func TestCLIFileTypesAreRecognizedFromJSON(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: `{"fileType":"none"}`, want: "none"},
		{raw: `{"fileType":"file"}`, want: "file"},
		{raw: `{"fileType":"folder"}`, want: "folder"},
		{raw: `{}`, want: ""},
	}
	for _, test := range tests {
		var got service.CLIToolArgument
		if err := json.Unmarshal([]byte(test.raw), &got); err != nil {
			t.Fatal(err)
		}
		if got.FileType != test.want {
			t.Errorf("fileType for %s = %q, want %q", test.raw, got.FileType, test.want)
		}
	}
}
