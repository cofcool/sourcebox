package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceboxCommandAliasesPreserveAndToggleMappings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var services Services

	const alias, command = "@my-command", "sourcebox --tool=converts --cmd=md5"
	stored, err := services.SourceboxCommandAliasStored("@helper", "sourcebox --tool=cHelper")
	if err != nil || !stored {
		t.Fatalf("default helper alias = %t, %v; want stored", stored, err)
	}

	if err := services.SetSourceboxCommandAlias(alias, command); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(home, ".mytool", "alias"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "alias my-command='sourcebox --tool=converts --cmd=md5'") {
		t.Fatalf("alias file does not use shell alias syntax: %q", content)
	}
	stored, err = services.SourceboxCommandAliasStored(alias, command)
	if err != nil || !stored {
		t.Fatalf("stored alias lookup = %t, %v", stored, err)
	}
	if err := services.SetSourceboxCommandAlias(alias, "new command"); err != nil {
		t.Fatal(err)
	}
	stored, err = services.SourceboxCommandAliasStored(alias, "new command")
	if err != nil || !stored {
		t.Fatalf("overwritten alias lookup = %t, %v", stored, err)
	}
	if err := services.RemoveSourceboxCommandAlias(alias, "new command"); err != nil {
		t.Fatal(err)
	}
	stored, err = services.SourceboxCommandAliasStored(alias, "new command")
	if err != nil || stored {
		t.Fatalf("removed alias lookup = %t, %v; want absent", stored, err)
	}
	stored, err = services.SourceboxCommandAliasStored("@helper", "sourcebox --tool=cHelper")
	if err != nil || !stored {
		t.Fatalf("default alias after removal = %t, %v; want preserved", stored, err)
	}

	content, err = os.ReadFile(filepath.Join(home, ".mytool", "alias"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "alias my-command=") || !strings.Contains(string(content), "alias helper='sourcebox --tool=cHelper'") {
		t.Fatalf("alias file after removal = %q", content)
	}
}

func TestSourceboxCommandAliasUpdatesExistingFileAndRejectsInvalidAlias(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	aliasFile := filepath.Join(home, ".mytool", "alias")
	if err := os.MkdirAll(filepath.Dir(aliasFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(aliasFile, []byte("keep=existing command\nreplace=old command\nlegacy=legacy command\ninvalid line\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var services Services
	stored, err := services.SourceboxCommandAliasStored("@legacy", "legacy command")
	if err != nil || !stored {
		t.Fatalf("legacy alias lookup = %t, %v", stored, err)
	}
	if err := services.SetSourceboxCommandAlias("@replace", "new=command"); err != nil {
		t.Fatal(err)
	}
	if err := services.RemoveSourceboxCommandAlias("@replace", "different command"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(aliasFile)
	if err != nil {
		t.Fatal(err)
	}
	got := string(content)
	for _, line := range []string{
		"alias keep='existing command'",
		"alias replace='new=command'",
		"alias legacy='legacy command'",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("alias file %q does not preserve %q", got, line)
		}
	}
	if strings.Contains(got, "alias helper=") || strings.Contains(got, "invalid line") {
		t.Errorf("existing-file aliases changed unexpectedly: %q", got)
	}
	if err := services.SetSourceboxCommandAlias("@bad=name", "command"); err == nil {
		t.Fatal("expected alias containing '=' to be rejected")
	}
	if err := services.SetSourceboxCommandAlias("@multiline", "first\nsecond"); err == nil {
		t.Fatal("expected multiline alias targets to be rejected")
	}
	if err := services.SetSourceboxCommandAlias("@quoted", "echo 'single quoted'"); err != nil {
		t.Fatal(err)
	}
	stored, err = services.SourceboxCommandAliasStored("@quoted", "echo 'single quoted'")
	if err != nil || !stored {
		t.Fatalf("quoted alias lookup = %t, %v", stored, err)
	}
}
