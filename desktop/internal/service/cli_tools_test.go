package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/example/thesourcebox-desktop/internal/store"
)

func TestLoadArgumentsAndBuildTerminalCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX executable script")
	}
	executable := filepath.Join(t.TempDir(), "sourcebox")
	script := `#!/bin/sh
if [ "$1" = "--jsonArgs=converts" ]; then
  printf '%s\n' '[{"key":"cmd","desc":"Operation","val":"md5","required":true,"demo":"md5","fileType":"none"},{"key":"in","desc":"Input","val":"","required":false,"demo":"hello"},{"key":"files","desc":"Input files","val":"","required":false,"demo":"","fileType":"file"},{"key":"folder","desc":"Input directory","val":"","required":false,"demo":"","fileType":"folder"}]'
  exit 0
fi
printf '%s\n' "$@"
`
	if err := os.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	arguments, err := readCLIToolArguments(executable, "converts")
	if err != nil {
		t.Fatal(err)
	}
	if len(arguments) != 4 || arguments[0].Key != "cmd" || !arguments[0].Required ||
		arguments[0].Description != "Operation" || arguments[0].DefaultValue != "md5" ||
		arguments[0].FileType != "none" || arguments[1].DefaultValue != "" ||
		arguments[2].FileType != "file" || arguments[3].FileType != "folder" {
		t.Fatalf("loaded CLI arguments = %+v", arguments)
	}
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	services := New(db)
	if err := services.SetSourceboxCLIPath(executable); err != nil {
		t.Fatal(err)
	}
	command, err := services.CLIToolCommand(
		CLITool{ID: "converts", Arguments: arguments},
		map[string]string{"cmd": "md5", "in": "literal $(touch should-not-run)"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(command) != 4 || command[0] != executable || command[1] != "--tool=converts" ||
		command[2] != "--cmd=md5" || command[3] != "--in=literal $(touch should-not-run)" {
		t.Fatalf("terminal command = %#v", command)
	}
}

func TestKnownCLIToolIDsAreStaticAndUnknownArgumentRequestsAreRejected(t *testing.T) {
	ids := KnownCLIToolIDs()
	if !isKnownCLITool("converts") || !isKnownCLITool("htmlDown") {
		t.Fatalf("known CLI tool IDs = %#v", ids)
	}
	if _, err := readCLIToolArguments("missing-sourcebox", "unknown"); err == nil ||
		!strings.Contains(err.Error(), "unknown CLI tool") {
		t.Fatalf("unknown tool error = %v", err)
	}
}

func TestSourceboxCLIPathConfigurationAndPATHFallback(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	services := New(db)

	binDir := t.TempDir()
	executable := filepath.Join(binDir, "sourcebox")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	if err := services.SetSourceboxCLIPath(executable); err != nil {
		t.Fatal(err)
	}
	configured, err := services.SourceboxCLIPath()
	if err != nil {
		t.Fatal(err)
	}
	if configured != executable {
		t.Fatalf("configured path = %q, want %q", configured, executable)
	}
	if err := services.SetSourceboxCLIPath(filepath.Join(binDir, "missing")); err == nil {
		t.Fatal("expected invalid executable path to fail")
	}
	if err := services.SetSourceboxCLIPath(""); err != nil {
		t.Fatal(err)
	}
	resolved, err := services.resolveSourceboxCLI()
	if err != nil {
		t.Fatal(err)
	}
	if resolved != executable {
		t.Fatalf("PATH fallback = %q, want %q", resolved, executable)
	}
}

func TestResolveSourceboxCLIPathExpandsHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX executable script")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	binDir := filepath.Join(home, "bin")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(binDir, "sourcebox")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveExecutablePath("~/bin/sourcebox")
	if err != nil {
		t.Fatal(err)
	}
	if resolved != executable {
		t.Fatalf("expanded path = %q, want %q", resolved, executable)
	}
}

func TestBuildCLIToolArgumentsValidatesRequiredAndConfiguredKeys(t *testing.T) {
	tool := CLITool{
		ID: "converts",
		Arguments: []CLIToolArgument{
			{Key: "cmd", Required: true},
			{Key: "in"},
		},
	}
	if _, err := buildCLIToolArguments(tool, map[string]string{"in": "hello"}); err == nil {
		t.Fatal("expected a missing required argument to fail")
	}
	if _, err := buildCLIToolArguments(tool, map[string]string{"cmd": "md5", "unexpected": "value"}); err == nil {
		t.Fatal("expected an unconfigured argument to fail")
	}
	args, err := buildCLIToolArguments(tool, map[string]string{"cmd": "md5", "in": ""})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(args, " ") != "--tool=converts --cmd=md5" {
		t.Fatalf("CLI args = %#v", args)
	}
}
