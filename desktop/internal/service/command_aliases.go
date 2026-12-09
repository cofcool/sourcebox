package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/example/thesourcebox-desktop/internal/app"
)

type commandAlias struct {
	name    string
	command string
}

var initialCommandAliases = []commandAlias{
	{name: "helper", command: "sourcebox --tool=cHelper"},
	{name: "mnow", command: "sourcebox --tool=converts --cmd=now"},
	{name: "mmd5", command: "sourcebox --tool=converts --cmd=md5"},
	{name: "mhdate", command: "sourcebox --tool=converts --cmd=hdate"},
	{name: "mtimesp", command: "sourcebox --tool=converts --cmd=timesp"},
	{name: "mlower", command: "sourcebox --tool=converts --cmd=lower"},
	{name: "mupper", command: "sourcebox --tool=converts --cmd=upper"},
}

func (s *Services) SourceboxCommandAliasStored(alias, command string) (bool, error) {
	name, err := normalizeSourceboxCommandAlias(alias)
	if err != nil {
		return false, err
	}
	aliases, err := readSourceboxCommandAliases()
	if err != nil {
		return false, err
	}
	for _, entry := range aliases {
		if entry.name == name {
			return entry.command == command, nil
		}
	}
	return false, nil
}

func (s *Services) SetSourceboxCommandAlias(alias, command string) error {
	name, err := normalizeSourceboxCommandAlias(alias)
	if err != nil {
		return err
	}
	if strings.TrimSpace(command) == "" {
		return errors.New("command cannot be empty")
	}
	if strings.ContainsAny(command, "\r\n") {
		return errors.New("command alias target must fit on one line")
	}
	aliases, err := readSourceboxCommandAliases()
	if err != nil {
		return err
	}
	found := false
	for index := range aliases {
		if aliases[index].name == name {
			aliases[index].command = command
			found = true
			break
		}
	}
	if !found {
		aliases = append(aliases, commandAlias{name: name, command: command})
	}
	return writeSourceboxCommandAliases(aliases)
}

func (s *Services) RemoveSourceboxCommandAlias(alias, command string) error {
	name, err := normalizeSourceboxCommandAlias(alias)
	if err != nil {
		return err
	}
	aliases, err := readSourceboxCommandAliases()
	if err != nil {
		return err
	}
	filtered := aliases[:0]
	for _, entry := range aliases {
		if entry.name != name || entry.command != command {
			filtered = append(filtered, entry)
		}
	}
	return writeSourceboxCommandAliases(filtered)
}

func normalizeSourceboxCommandAlias(alias string) (string, error) {
	name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(alias), "@"))
	if name == "" || strings.ContainsAny(name, "= \t\r\n") {
		return "", errors.New("alias must be a non-empty name without whitespace or '='")
	}
	return name, nil
}

func sourceboxCommandAliasPath() (string, error) {
	path, err := app.AppFile("alias")
	if err != nil {
		return "", fmt.Errorf("resolve Sourcebox alias file path: %w", err)
	}
	return path, nil
}

func readSourceboxCommandAliases() ([]commandAlias, error) {
	path, err := sourceboxCommandAliasPath()
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return append([]commandAlias(nil), initialCommandAliases...), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Sourcebox alias file %q: %w", path, err)
	}

	aliases := make([]commandAlias, 0)
	seen := make(map[string]struct{})
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if after, ok := strings.CutPrefix(line, "alias "); ok {
			line = after
		}
		name, command, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		command = unquoteSourceboxAliasCommand(command)
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		aliases = append(aliases, commandAlias{name: name, command: command})
	}
	return aliases, nil
}

func writeSourceboxCommandAliases(aliases []commandAlias) error {
	path, err := sourceboxCommandAliasPath()
	if err != nil {
		return err
	}
	lines := make([]string, 0, len(aliases))
	for _, entry := range aliases {
		lines = append(lines, "alias "+entry.name+"="+quoteSourceboxAliasCommand(entry.command))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create Sourcebox config directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		return fmt.Errorf("write Sourcebox alias file %q: %w", path, err)
	}
	return nil
}

func quoteSourceboxAliasCommand(command string) string {
	return "'" + strings.ReplaceAll(command, "'", "'\\''") + "'"
}

func unquoteSourceboxAliasCommand(command string) string {
	if len(command) < 2 || command[0] != '\'' || command[len(command)-1] != '\'' {
		return command
	}
	quoted := command[1 : len(command)-1]
	return strings.ReplaceAll(quoted, "'\\''", "'")
}
