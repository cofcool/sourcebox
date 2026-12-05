package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const sourceboxCLIExecutable = "sourcebox"

type CLIToolArgument struct {
	Key          string `json:"key"`
	Description  string `json:"desc"`
	DefaultValue string `json:"val"`
	Required     bool   `json:"required"`
	Demo         string `json:"demo"`
}

type CLITool struct {
	ID        string
	Arguments []CLIToolArgument
}

var knownCLIToolIDs = []string{
	"gitCommits2Log", "converts", "dirWebServer",
	"lanShare", "rename", "json", "htmlDown",
	"fileTools", "netUtils", "jsonex",
}

func KnownCLIToolIDs() []string {
	return append([]string(nil), knownCLIToolIDs...)
}

func (s *Services) CLIToolArguments(toolID string) ([]CLIToolArgument, error) {
	return readCLIToolArguments(sourceboxCLIExecutable, toolID)
}

func readCLIToolArguments(executable, toolID string) ([]CLIToolArgument, error) {
	if !isKnownCLITool(toolID) {
		return nil, fmt.Errorf("unknown CLI tool %q", toolID)
	}
	path, err := exec.LookPath(executable)
	if err != nil {
		return nil, fmt.Errorf("find Sourcebox CLI %q: %w", executable, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stdout, stderr, err := runCLIProcess(ctx, path, []string{"--jsonArgs=" + toolID}, 2<<20)
	if err != nil {
		return nil, fmt.Errorf("load CLI tool %q arguments: %w: %s", toolID, err, strings.TrimSpace(stderr))
	}
	var arguments []CLIToolArgument
	if err := json.Unmarshal([]byte(stdout), &arguments); err != nil {
		return nil, fmt.Errorf("decode CLI tool %q arguments: %w", toolID, err)
	}
	seen := make(map[string]struct{}, len(arguments))
	for _, argument := range arguments {
		if strings.TrimSpace(argument.Key) == "" {
			return nil, fmt.Errorf("CLI tool %q contains an argument without a key", toolID)
		}
		if _, exists := seen[argument.Key]; exists {
			return nil, fmt.Errorf("CLI tool %q contains duplicate argument %q", toolID, argument.Key)
		}
		seen[argument.Key] = struct{}{}
	}
	return arguments, nil
}

func isKnownCLITool(toolID string) bool {
	for _, id := range knownCLIToolIDs {
		if id == toolID {
			return true
		}
	}
	return false
}

func (s *Services) CLIToolCommand(tool CLITool, values map[string]string) ([]string, error) {
	args, err := buildCLIToolArguments(tool, values)
	if err != nil {
		return nil, err
	}
	return append([]string{sourceboxCLIExecutable}, args...), nil
}

func (s *Services) CLIToolCommandPreview(tool CLITool, values map[string]string) (string, error) {
	command, err := s.CLIToolCommand(tool, values)
	if err != nil {
		return "", err
	}
	return commandPreview(command[0], command[1:]), nil
}

func buildCLIToolArguments(tool CLITool, values map[string]string) ([]string, error) {
	if !isKnownCLITool(tool.ID) {
		return nil, fmt.Errorf("unknown CLI tool %q", tool.ID)
	}
	arguments := []string{"--tool=" + tool.ID}
	known := make(map[string]CLIToolArgument, len(tool.Arguments))
	for _, argument := range tool.Arguments {
		known[argument.Key] = argument
	}
	for key := range values {
		if _, ok := known[key]; !ok {
			return nil, fmt.Errorf("unsupported argument %q for CLI tool %q", key, tool.ID)
		}
	}
	for _, argument := range tool.Arguments {
		value := values[argument.Key]
		if argument.Required && strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("required argument %q is missing", argument.Key)
		}
		if value != "" {
			arguments = append(arguments, "--"+argument.Key+"="+value)
		}
	}
	return arguments, nil
}

func runCLIProcess(
	ctx context.Context,
	executable string,
	args []string,
	maxOutput int,
) (string, string, error) {
	command := exec.CommandContext(ctx, executable, args...)
	stdout := &cappedBuffer{max: maxOutput}
	stderr := &cappedBuffer{max: maxOutput}
	command.Stdout, command.Stderr = stdout, stderr
	err := command.Run()
	return stdout.String(), stderr.String(), err
}

func commandPreview(executable string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, executable)
	for _, arg := range args {
		if strings.ContainsAny(arg, " \t\n\"'") {
			parts = append(parts, fmt.Sprintf("%q", arg))
		} else {
			parts = append(parts, arg)
		}
	}
	return strings.Join(parts, " ")
}
