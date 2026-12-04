package fstools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchFilesToolMatchesGlobAndContext(t *testing.T) {
	workspace := t.TempDir()
	writeSearchFixture(t, filepath.Join(workspace, "src", "main.go"), "before\nneedle\nafter\n")
	writeSearchFixture(t, filepath.Join(workspace, "docs", "readme.md"), "needle in docs\n")

	tool := NewSearchFilesTool(workspace, true)
	result := tool.Execute(context.Background(), map[string]any{
		"path":          "src",
		"query":         "needle",
		"glob":          "*.go",
		"context_lines": 1,
	})
	if result.IsError {
		t.Fatalf("search failed: %s", result.ForLLM)
	}
	for _, want := range []string{"src/main.go", "> 2 | needle", "  1 | before", "  3 | after"} {
		if !strings.Contains(result.ForLLM, want) {
			t.Fatalf("result missing %q:\n%s", want, result.ForLLM)
		}
	}
	if strings.Contains(result.ForLLM, "readme.md") {
		t.Fatalf("glob should exclude readme.md:\n%s", result.ForLLM)
	}
}

func TestSearchFilesToolSupportsDoubleStarGlobAndLiteralQuery(t *testing.T) {
	workspace := t.TempDir()
	writeSearchFixture(t, filepath.Join(workspace, "docs", "guide", "intro.md"), "Use A+B here\n")
	writeSearchFixture(t, filepath.Join(workspace, "docs", "guide", "intro.txt"), "Use A+B here\n")

	tool := NewSearchFilesTool(workspace, true)
	result := tool.Execute(context.Background(), map[string]any{
		"path":    "docs",
		"query":   "a+b",
		"literal": true,
		"glob":    "**/*.md",
	})
	if result.IsError {
		t.Fatalf("search failed: %s", result.ForLLM)
	}
	if !strings.Contains(result.ForLLM, "docs/guide/intro.md") {
		t.Fatalf("expected markdown match:\n%s", result.ForLLM)
	}
	if strings.Contains(result.ForLLM, "intro.txt") {
		t.Fatalf("glob should exclude txt file:\n%s", result.ForLLM)
	}
}

func TestSearchFilesToolDoesNotOvercountTruncatedResults(t *testing.T) {
	workspace := t.TempDir()
	writeSearchFixture(t, filepath.Join(workspace, "a.txt"), "needle\n")
	writeSearchFixture(t, filepath.Join(workspace, "b.txt"), "needle\n")

	tool := NewSearchFilesTool(workspace, true)
	result := tool.Execute(context.Background(), map[string]any{"query": "needle", "max_results": 1})
	if result.IsError {
		t.Fatalf("search failed: %s", result.ForLLM)
	}
	if !strings.Contains(result.ForLLM, "Found 1 matching line(s) in 1 file(s)") {
		t.Fatalf("unexpected result summary:\n%s", result.ForLLM)
	}
	if strings.Contains(result.ForLLM, "b.txt") {
		t.Fatalf("truncated result should not claim b.txt was included:\n%s", result.ForLLM)
	}
}

func TestSearchFilesToolRejectsPathOutsideWorkspace(t *testing.T) {
	workspace := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeSearchFixture(t, outside, "needle\n")

	tool := NewSearchFilesTool(workspace, true)
	result := tool.Execute(context.Background(), map[string]any{"path": outside, "query": "needle"})
	if !result.IsError || !strings.Contains(result.ForLLM, "outside the workspace") {
		t.Fatalf("expected workspace restriction, got %#v", result)
	}
}

func writeSearchFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
