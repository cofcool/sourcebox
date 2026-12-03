package service

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLoadArgumentsForKnownCLIToolAndRunIt(t *testing.T) {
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
	result, err := runCLITool(
		context.Background(), executable, CLITool{ID: "converts", Arguments: arguments},
		map[string]string{"cmd": "md5", "in": "literal $(touch should-not-run)"}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || !strings.Contains(result.Stdout, "--tool=converts") ||
		!strings.Contains(result.Stdout, "--cmd=md5") ||
		!strings.Contains(result.Stdout, "--in=literal $(touch should-not-run)") {
		t.Fatalf("CLI execution result = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(executable), "should-not-run")); !os.IsNotExist(err) {
		t.Fatalf("argument was interpreted by a shell: %v", err)
	}
}

func TestRunCLIToolCanBeInterrupted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses Unix process signals")
	}
	executable := filepath.Join(t.TempDir(), "sourcebox")
	t.Setenv("SOURCEBOX_CLI_INTERRUPT_HELPER", "1")
	readyFile := filepath.Join(t.TempDir(), "ready")
	t.Setenv("SOURCEBOX_CLI_INTERRUPT_READY", readyFile)
	script := fmt.Sprintf("#!/bin/sh\nexec %q -test.run=^TestCLIInterruptHelperProcess$\n", os.Args[0])
	if err := os.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := time.Now()
	type runResult struct {
		result CLIToolRunResult
		err    error
	}
	resultCh := make(chan runResult, 1)
	go func() {
		result, err := runCLITool(ctx, executable, CLITool{ID: "converts"}, map[string]string{}, nil)
		resultCh <- runResult{result: result, err: err}
	}()
	readyDeadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(readyFile); err == nil {
			break
		}
		if time.Now().After(readyDeadline) {
			t.Fatal("interrupt helper did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	var result CLIToolRunResult
	select {
	case run := <-resultCh:
		if run.err != nil {
			t.Fatal(run.err)
		}
		result = run.result
	case <-time.After(4 * time.Second):
		t.Fatal("interrupt did not stop the CLI process")
	}
	if result.ExitCode == 0 || !strings.Contains(result.Stdout, "interrupted") {
		t.Fatalf("interrupted CLI result = %+v", result)
	}
	if time.Since(started) > 4*time.Second {
		t.Fatalf("interrupt took too long: %s", time.Since(started))
	}
}

func TestRunCLIToolStreamsOutputBeforeExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX executable script")
	}
	executable := filepath.Join(t.TempDir(), "sourcebox")
	script := `#!/bin/sh
printf 'started'
sleep 1
printf 'finished'
`
	if err := os.WriteFile(executable, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	type runResult struct {
		result CLIToolRunResult
		err    error
	}
	outputs := make(chan string, 8)
	done := make(chan runResult, 1)
	go func() {
		result, err := runCLITool(
			context.Background(), executable, CLITool{ID: "converts"}, map[string]string{},
			func(stream, chunk string) {
				outputs <- stream + ":" + chunk
			},
		)
		done <- runResult{result: result, err: err}
	}()

	select {
	case output := <-outputs:
		if output != "stdout:started" {
			t.Fatalf("first streamed output = %q", output)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("CLI output was not streamed while the process was running")
	}
	select {
	case <-done:
		t.Fatal("CLI process completed before its delayed output")
	default:
	}

	select {
	case run := <-done:
		if run.err != nil {
			t.Fatal(run.err)
		}
		if run.result.Stdout != "startedfinished" {
			t.Fatalf("captured stdout = %q", run.result.Stdout)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("CLI process did not complete")
	}
}

func TestCLIInterruptHelperProcess(t *testing.T) {
	if os.Getenv("SOURCEBOX_CLI_INTERRUPT_HELPER") != "1" {
		return
	}
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	if err := os.WriteFile(os.Getenv("SOURCEBOX_CLI_INTERRUPT_READY"), []byte("ready"), 0o600); err != nil {
		t.Fatal(err)
	}
	<-interrupt
	fmt.Print("interrupted")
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
