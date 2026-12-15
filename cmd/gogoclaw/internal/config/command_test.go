package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	cmdconfig "github.com/biaobiaobiao108/gogoclaw/cmd/gogoclaw/internal/config"
	pkgconfig "github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

func TestConfigCommandStructure(t *testing.T) {
	root := cmdconfig.NewConfigCommand()
	if root.Use != "config" {
		t.Fatalf("root Use = %q, want %q", root.Use, "config")
	}
	reset, _, err := root.Find([]string{"reset"})
	if err != nil {
		t.Fatalf("Find reset: %v", err)
	}
	if reset == nil || reset.Name() != "reset" {
		t.Fatalf("reset command = %v", reset)
	}
	force := reset.Flags().Lookup("force")
	if force == nil {
		t.Fatal("reset --force flag missing")
	}
	if force.Shorthand != "f" {
		t.Fatalf("force shorthand = %q, want %q", force.Shorthand, "f")
	}
}

func TestConfigResetForceRestoresDefaultsAndBacksUp(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	original := []byte(`{"version":2,"gateway":{"host":"localhost","port":9999}}`)
	if err := os.WriteFile(configPath, original, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	t.Setenv(pkgconfig.EnvConfig, configPath)

	root := cmdconfig.NewConfigCommand()
	root.SetArgs([]string{"reset", "--force"})
	if err := root.Execute(); err != nil {
		t.Fatalf("config reset --force: %v", err)
	}

	cfg, err := pkgconfig.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig after reset: %v", err)
	}
	if cfg.Gateway.Port != 18790 {
		t.Fatalf("port after reset = %d, want default 18790", cfg.Gateway.Port)
	}

	backups, err := filepath.Glob(configPath + ".*.bak")
	if err != nil {
		t.Fatalf("glob backups: %v", err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %v, want exactly one", backups)
	}
	content, err := os.ReadFile(backups[0])
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if !strings.Contains(string(content), "9999") {
		t.Fatalf("backup does not contain original port: %s", content)
	}
}

func TestConfigResetRejectsExtraArgs(t *testing.T) {
	root := cmdconfig.NewConfigCommand()
	root.SetArgs([]string{"reset", "extra"})
	if err := root.Execute(); err == nil {
		t.Fatal("config reset with extra arg succeeded, want error")
	}
}
