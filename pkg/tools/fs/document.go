package fstools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/chatproject"
)

const (
	maxExtractDocumentFileBytes = 64 * 1024 * 1024
	defaultExtractDocumentChars = 20_000
	maxExtractDocumentChars     = 50_000
)

// ExtractDocumentTool exposes the existing document text extractors to the
// agent without requiring shell utilities or external binaries.
type ExtractDocumentTool struct {
	workspace  string
	restrict   bool
	allowPaths []*regexp.Regexp
}

func NewExtractDocumentTool(workspace string, restrict bool, allowPaths ...[]*regexp.Regexp) *ExtractDocumentTool {
	var patterns []*regexp.Regexp
	if len(allowPaths) > 0 {
		patterns = allowPaths[0]
	}
	return &ExtractDocumentTool{workspace: workspace, restrict: restrict, allowPaths: patterns}
}

func (t *ExtractDocumentTool) Name() string { return "extract_document" }

func (t *ExtractDocumentTool) Policy() ToolPolicy { return RetrievalPolicy() }

func (t *ExtractDocumentTool) Description() string {
	return "Extract text from a local PDF, DOCX, XLSX, PPTX, or supported text file. Returns page, paragraph, sheet-row, slide, or line locators. Use offset and max_chars to continue through large documents."
}

func (t *ExtractDocumentTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "Path to the document. Relative paths are resolved from the workspace.",
			},
			"offset": map[string]any{
				"type":        "integer",
				"description": "Character offset in the extracted text. Defaults to 0.",
				"default":     0,
			},
			"max_chars": map[string]any{
				"type":        "integer",
				"description": "Maximum extracted characters to return, from 1000 to 50000. Defaults to 20000.",
				"default":     defaultExtractDocumentChars,
			},
		},
		"required": []string{"path"},
	}
}

func (t *ExtractDocumentTool) Execute(ctx context.Context, args map[string]any) *ToolResult {
	if err := ctx.Err(); err != nil {
		return ErrorResult(err.Error())
	}
	path, _ := args["path"].(string)
	if strings.TrimSpace(path) == "" {
		return ErrorResult("path is required")
	}

	resolved, err := validatePathWithAllowPaths(path, t.workspace, t.restrict, t.allowPaths)
	if err != nil {
		return ErrorResult(fmt.Sprintf("invalid path: %v", err))
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return ErrorResult(fmt.Sprintf("file not found: %v", err))
	}
	if info.IsDir() {
		return ErrorResult("path is a directory, expected a document file")
	}
	if !info.Mode().IsRegular() {
		return ErrorResult("path is not a regular file")
	}
	if info.Size() > maxExtractDocumentFileBytes {
		return ErrorResult(fmt.Sprintf("file too large: %d bytes (max %d bytes)", info.Size(), maxExtractDocumentFileBytes))
	}
	filename := filepath.Base(resolved)
	if !chatproject.Supported(filename) {
		return ErrorResult(fmt.Sprintf("unsupported document type %q", filepath.Ext(filename)))
	}

	offset, err := getInt64Arg(args, "offset", 0)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if offset < 0 {
		return ErrorResult("offset must be >= 0")
	}
	maxChars, err := getInt64Arg(args, "max_chars", defaultExtractDocumentChars)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if maxChars < 1000 {
		maxChars = 1000
	}
	if maxChars > maxExtractDocumentChars {
		maxChars = maxExtractDocumentChars
	}

	sections, err := chatproject.Extract(resolved, filename)
	if err != nil {
		return ErrorResult(fmt.Sprintf("failed to extract document: %v", err))
	}
	if err := ctx.Err(); err != nil {
		return ErrorResult(err.Error())
	}

	var body strings.Builder
	for _, section := range sections {
		body.WriteString("[")
		body.WriteString(section.Locator)
		body.WriteString("]\n")
		body.WriteString(section.Content)
		body.WriteString("\n\n")
	}
	text := []rune(strings.TrimSpace(body.String()))
	if len(text) == 0 {
		return ErrorResult("document contains no extractable text")
	}
	if offset >= int64(len(text)) {
		return ErrorResult(fmt.Sprintf("offset %d is beyond the extracted text length %d", offset, len(text)))
	}

	start := int(offset)
	end := start + int(maxChars)
	if end > len(text) {
		end = len(text)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "Document: %s\nSections: %d\nRange: characters %d-%d of %d\n\n", filename, len(sections), start+1, end, len(text))
	out.WriteString(string(text[start:end]))
	if end < len(text) {
		fmt.Fprintf(&out, "\n\n[More text available. Continue with offset=%d.]", end)
	}
	return NewToolResult(out.String())
}
