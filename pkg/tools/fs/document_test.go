package fstools

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractDocumentToolReadsDOCX(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, "sample.docx")
	writeDocumentZipFixture(t, path, map[string]string{
		"word/document.xml": `<?xml version="1.0"?><w:document xmlns:w="w"><w:body>` +
			`<w:p><w:r><w:t>Project brief</w:t></w:r></w:p>` +
			`<w:p><w:r><w:t>Second paragraph</w:t></w:r></w:p></w:body></w:document>`,
	})

	tool := NewExtractDocumentTool(workspace, true)
	result := tool.Execute(context.Background(), map[string]any{"path": "sample.docx"})
	if result.IsError {
		t.Fatalf("ExtractDocument returned error: %s", result.ForLLM)
	}
	for _, want := range []string{"Document: sample.docx", "[Paragraph 1]", "Project brief", "[Paragraph 2]"} {
		if !strings.Contains(result.ForLLM, want) {
			t.Fatalf("result missing %q:\n%s", want, result.ForLLM)
		}
	}
}

func TestExtractDocumentToolPaginatesText(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, "notes.md")
	if err := os.WriteFile(path, []byte(strings.Repeat("alpha beta gamma delta\n", 300)), 0o600); err != nil {
		t.Fatal(err)
	}

	tool := NewExtractDocumentTool(workspace, true)
	first := tool.Execute(context.Background(), map[string]any{"path": "notes.md", "max_chars": 1000})
	if first.IsError {
		t.Fatalf("first extraction failed: %s", first.ForLLM)
	}
	if !strings.Contains(first.ForLLM, "[More text available. Continue with offset=1000.]") {
		t.Fatalf("first extraction did not advertise continuation:\n%s", first.ForLLM)
	}
	second := tool.Execute(context.Background(), map[string]any{"path": "notes.md", "offset": 1000, "max_chars": 1000})
	if second.IsError {
		t.Fatalf("second extraction failed: %s", second.ForLLM)
	}
	if !strings.Contains(second.ForLLM, "Range: characters 1001-2000") {
		t.Fatalf("unexpected second range:\n%s", second.ForLLM)
	}
}

func TestExtractDocumentToolRejectsPathOutsideWorkspace(t *testing.T) {
	workspace := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	tool := NewExtractDocumentTool(workspace, true)
	result := tool.Execute(context.Background(), map[string]any{"path": outside})
	if !result.IsError || !strings.Contains(result.ForLLM, "outside the workspace") {
		t.Fatalf("expected workspace restriction, got %#v", result)
	}
}

func writeDocumentZipFixture(t *testing.T, path string, files map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	archive := zip.NewWriter(file)
	for name, content := range files {
		writer, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
}
