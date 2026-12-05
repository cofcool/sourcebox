package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadArgumentsAndBuildTerminalCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX executable script")
	}
	executable := filepath.Join(t.TempDir(), "sourcebox")
	script := `#!/bin/sh
if [ "$1" = "--jsonArgs=converts" ]; then
  printf '%s\n' '[{"key":"cmd","desc":"Operation","val":"md5","required":true,"demo":"md5"},{"key":"in","desc":"Input","val":"","required":false,"demo":"hello"}]'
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
	if len(arguments) != 2 || arguments[0].Key != "cmd" || !arguments[0].Required ||
		arguments[0].Description != "Operation" || arguments[0].DefaultValue != "md5" ||
		arguments[1].DefaultValue != "" {
		t.Fatalf("loaded CLI arguments = %+v", arguments)
	}
	command, err := (&Services{}).CLIToolCommand(
		CLITool{ID: "converts", Arguments: arguments},
		map[string]string{"cmd": "md5", "in": "literal $(touch should-not-run)"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(command) != 4 || command[0] != "sourcebox" || command[1] != "--tool=converts" ||
		command[2] != "--cmd=md5" || command[3] != "--in=literal $(touch should-not-run)" {
		t.Fatalf("terminal command = %#v", command)
	}
}

func TestKnownCLIToolIDsAreStaticAndUnknownArgumentRequestsAreRejected(t *testing.T) {
	ids := KnownCLIToolIDs()
	if len(ids) != 24 || !isKnownCLITool("converts") || !isKnownCLITool("hisRecord") {
		t.Fatalf("known CLI tool IDs = %#v", ids)
	}
	if _, err := readCLIToolArguments("missing-sourcebox", "unknown"); err == nil ||
		!strings.Contains(err.Error(), "unknown CLI tool") {
		t.Fatalf("unknown tool error = %v", err)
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
