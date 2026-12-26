package bootstrap

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPanelRuntimes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a shell stub")
	}
	root := t.TempDir()
	for _, key := range []string{"MISE_DATA_DIR", "MISE_CONFIG_DIR", "MISE_GLOBAL_CONFIG_FILE", "MISE_STATE_DIR", "MISE_AUTO_INSTALL", "MISE_EXEC_AUTO_INSTALL"} {
		t.Setenv(key, "")
	}
	t.Setenv("BH_ROOT_DIR", root)
	t.Setenv("HOME", root)
	host := filepath.Join(root, ".local", "share", "mise", "installs", "go", "1", "bin")
	t.Setenv("PATH", host+":"+root)
	stub := `#!/bin/sh
printf '%s\n' "$*" >> "$MISE_DATA_DIR/calls"
printf '%s\n' "[tools]" > "$MISE_GLOBAL_CONFIG_FILE"
`
	if err := os.WriteFile(filepath.Join(root, "mise"), []byte(stub), 0755); err != nil {
		t.Fatal(err)
	}
	dir := configureRuntimes()
	if dir != filepath.Join(root, "envs", "mise") || os.Getenv("MISE_CONFIG_DIR") != dir || os.Getenv("MISE_DATA_DIR") != dir {
		t.Fatalf("unexpected mise dir %q", dir)
	}
	if got := os.Getenv("PATH"); strings.Contains(got, host) || !strings.HasPrefix(got, filepath.Join(dir, "shims")+":") {
		t.Fatalf("unexpected PATH %s", got)
	}
	if err := installDefaultRuntimes(dir); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "config.toml")
	custom := "[tools]\nruby = '3'\n"
	if err := os.WriteFile(config, []byte(custom), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installDefaultRuntimes(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(config)
	if err != nil || string(data) != custom {
		t.Fatal("existing runtime selection changed")
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil || string(calls) != "use -g --pin node@24 python@3.14\n" {
		t.Fatalf("unexpected setup commands %q: %v", calls, err)
	}
}

func TestManagedRuntimes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MISE_DATA_DIR", dir)
	if configureRuntimes() != "" || os.Getenv("MISE_DATA_DIR") != dir {
		t.Fatal("explicit Mise directory must be preserved")
	}
}
