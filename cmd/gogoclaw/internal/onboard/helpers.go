package onboard

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/biaobiaobiao108/gogoclaw/cmd/gogoclaw/internal"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

func bootstrap() error {
	configPath := internal.GetConfigPath()
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		cfg := config.DefaultConfig()
		if err := config.SaveConfig(configPath, cfg); err != nil {
			return fmt.Errorf("save initial config: %w", err)
		}
		if err := copyEmbeddedToTarget(cfg.WorkspacePath()); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return nil
}

func copyEmbeddedToTarget(targetDir string) error {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}
	return fs.WalkDir(embeddedFiles, "workspace", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := embeddedFiles.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read embedded file %s: %w", path, err)
		}
		relative, err := filepath.Rel("workspace", path)
		if err != nil {
			return err
		}
		if relative == "AGENTS.md" || relative == "IDENTITY.md" {
			return nil
		}
		targetPath := filepath.Join(targetDir, relative)
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return err
		}
		return os.WriteFile(targetPath, data, 0o644)
	})
}
