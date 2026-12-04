package gogoclaw

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/skills"
)

func TestOnboardWorkspaceSkillsLoad(t *testing.T) {
	entries, err := fs.ReadDir(OnboardWorkspace, "workspace/skills")
	if err != nil {
		t.Fatalf("read embedded skills: %v", err)
	}

	workspace := t.TempDir()
	for _, entry := range entries {
		if !entry.IsDir() {
			t.Fatalf("workspace/skills/%s is not a skill directory", entry.Name())
		}
		copyEmbeddedTree(t, path.Join("workspace/skills", entry.Name()), filepath.Join(workspace, "skills", entry.Name()))
	}

	loader := skills.NewSkillsLoader(workspace, "", "")
	loaded := loader.ListSkills()
	if len(loaded) != len(entries) {
		t.Fatalf("loaded %d skills, want %d", len(loaded), len(entries))
	}

	byName := make(map[string]skills.SkillInfo, len(loaded))
	for _, skill := range loaded {
		byName[skill.Name] = skill
	}
	for _, entry := range entries {
		skill, ok := byName[entry.Name()]
		if !ok {
			t.Errorf("skill %q was not loaded with its directory name", entry.Name())
			continue
		}
		body, ok := loader.LoadSkill(skill.Name)
		if !ok {
			t.Errorf("load skill %q", skill.Name)
			continue
		}
		if strings.TrimSpace(body) == "" {
			t.Errorf("skill %q has an empty body", skill.Name)
		}
		if strings.Contains(body, "{baseDir}/") {
			t.Errorf("skill %q contains an unresolved {baseDir} placeholder", skill.Name)
		}
	}
}

func TestOnboardWorkspaceInstructionFilesArePresent(t *testing.T) {
	for _, name := range []string{
		"workspace/AGENT.md",
		"workspace/SOUL.md",
		"workspace/USER.md",
		"workspace/memory/MEMORY.md",
	} {
		content, err := fs.ReadFile(OnboardWorkspace, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if strings.TrimSpace(string(content)) == "" {
			t.Errorf("%s is empty", name)
		}
	}
}

func copyEmbeddedTree(t *testing.T, source, target string) {
	t.Helper()
	err := fs.WalkDir(OnboardWorkspace, source, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(filepath.FromSlash(source), filepath.FromSlash(name))
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		content, err := fs.ReadFile(OnboardWorkspace, name)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, content, 0o644)
	})
	if err != nil {
		t.Fatalf("copy embedded tree %s: %v", source, err)
	}
}
