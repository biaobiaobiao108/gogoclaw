package fstools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"
)

// EditFileTool edits a file by replacing old_text with new_text.
// The old_text must exist exactly in the file.
type EditFileTool struct {
	fs          fileSystem
	maxFileSize int64
}

// NewEditFileTool creates a new EditFileTool with optional directory restriction.
func NewEditFileTool(workspace string, restrict bool, allowPaths ...[]*regexp.Regexp) *EditFileTool {
	return NewEditFileToolWithLimit(workspace, restrict, DefaultMaxEditFileSize, allowPaths...)
}

func NewEditFileToolWithLimit(
	workspace string,
	restrict bool,
	maxFileSize int64,
	allowPaths ...[]*regexp.Regexp,
) *EditFileTool {
	var patterns []*regexp.Regexp
	if len(allowPaths) > 0 {
		patterns = allowPaths[0]
	}
	if maxFileSize <= 0 {
		maxFileSize = DefaultMaxEditFileSize
	}
	return &EditFileTool{
		fs:          buildFs(workspace, restrict, patterns),
		maxFileSize: maxFileSize,
	}
}

func (t *EditFileTool) Name() string {
	return "edit_file"
}

func (t *EditFileTool) Description() string {
	return "Edit a file by replacing old_text with new_text. The old_text must exist exactly in the file. Standard JSON escaping applies: \\n for newline and \\\\n for literal backslash-n."
}

func (t *EditFileTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "The file path to edit",
			},
			"old_text": map[string]any{
				"type":        "string",
				"description": "The exact text to find and replace. Standard JSON escaping applies: \\n for newline and \\\\n for literal backslash-n.",
			},
			"new_text": map[string]any{
				"type":        "string",
				"description": "The text to replace with. Standard JSON escaping applies: \\n for newline and \\\\n for literal backslash-n.",
			},
		},
		"required": []string{"path", "old_text", "new_text"},
	}
}

func (t *EditFileTool) Execute(ctx context.Context, args map[string]any) *ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		return ErrorResult("path is required")
	}

	oldText, ok := args["old_text"].(string)
	if !ok {
		return ErrorResult("old_text is required")
	}

	newText, ok := args["new_text"].(string)
	if !ok {
		return ErrorResult("new_text is required")
	}

	beforeContent, afterContent, err := editFile(t.fs, path, oldText, newText, t.maxFileSize)
	if err != nil {
		return ErrorResult(err.Error())
	}
	return DiffResult(path, beforeContent, afterContent)
}

type AppendFileTool struct {
	fs          fileSystem
	maxFileSize int64
}

func NewAppendFileTool(workspace string, restrict bool, allowPaths ...[]*regexp.Regexp) *AppendFileTool {
	return NewAppendFileToolWithLimit(workspace, restrict, DefaultMaxEditFileSize, allowPaths...)
}

func NewAppendFileToolWithLimit(
	workspace string,
	restrict bool,
	maxFileSize int64,
	allowPaths ...[]*regexp.Regexp,
) *AppendFileTool {
	var patterns []*regexp.Regexp
	if len(allowPaths) > 0 {
		patterns = allowPaths[0]
	}
	if maxFileSize <= 0 {
		maxFileSize = DefaultMaxEditFileSize
	}
	return &AppendFileTool{
		fs:          buildFs(workspace, restrict, patterns),
		maxFileSize: maxFileSize,
	}
}

func (t *AppendFileTool) Name() string {
	return "append_file"
}

func (t *AppendFileTool) Description() string {
	return "Append content to the end of a file. Standard JSON escaping applies: \\n for newline and \\\\n for literal backslash-n."
}

func (t *AppendFileTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "The file path to append to",
			},
			"content": map[string]any{
				"type":        "string",
				"description": "The content to append. Standard JSON escaping applies: \\n for newline and \\\\n for literal backslash-n.",
			},
		},
		"required": []string{"path", "content"},
	}
}

func (t *AppendFileTool) Execute(ctx context.Context, args map[string]any) *ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		return ErrorResult("path is required")
	}

	content, ok := args["content"].(string)
	if !ok {
		return ErrorResult("content is required")
	}

	if err := appendFile(t.fs, path, content, t.maxFileSize); err != nil {
		return ErrorResult(err.Error())
	}
	return SilentResult(fmt.Sprintf("Appended to %s", path))
}

// editFile reads the file via sysFs, performs the replacement, and writes back.
// It uses a fileSystem interface, allowing the same logic for both restricted and unrestricted modes.
func editFile(
	sysFs fileSystem,
	path, oldText, newText string,
	maxFileSize int64,
) ([]byte, []byte, error) {
	unlock := lockFileMutation(sysFs, path)
	defer unlock()

	info, err := sysFs.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, fmt.Errorf("failed to read file: file not found: %w", err)
		}
		return nil, nil, err
	}
	if maxFileSize > 0 && info.Size() > maxFileSize {
		return nil, nil, oversizedEditError(maxFileSize)
	}

	content, err := readEditFile(sysFs, path, maxFileSize)
	if err != nil {
		return nil, nil, err
	}
	if maxFileSize > 0 && int64(len(content)) > maxFileSize {
		return nil, nil, oversizedEditError(maxFileSize)
	}
	if maxFileSize > 0 && int64(len(newText)) > maxFileSize {
		return nil, nil, oversizedEditError(maxFileSize)
	}

	newContent, err := replaceEditContent(content, oldText, newText)
	if err != nil {
		return nil, nil, err
	}
	if maxFileSize > 0 && int64(len(newContent)) > maxFileSize {
		return nil, nil, oversizedEditError(maxFileSize)
	}

	if err := sysFs.WriteFileIfUnchanged(path, content, newContent); err != nil {
		return nil, nil, err
	}

	return content, newContent, nil
}

// appendFile reads the existing content (if any) via sysFs, appends new content, and writes back.
func appendFile(sysFs fileSystem, path, appendContent string, maxFileSize int64) error {
	unlock := lockFileMutation(sysFs, path)
	defer unlock()

	info, statErr := sysFs.Stat(path)
	fileExists := statErr == nil
	if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
		return statErr
	}
	if fileExists && maxFileSize > 0 && info.Size() > maxFileSize {
		return oversizedEditError(maxFileSize)
	}

	content, err := readEditFile(sysFs, path, maxFileSize)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if maxFileSize > 0 && int64(len(content))+int64(len(appendContent)) > maxFileSize {
		return oversizedEditError(maxFileSize)
	}

	newContent := make([]byte, 0, len(content)+len(appendContent))
	newContent = append(newContent, content...)
	newContent = append(newContent, appendContent...)
	if fileExists {
		return sysFs.WriteFileIfUnchanged(path, content, newContent)
	}
	return sysFs.WriteFileNew(path, newContent)
}

func oversizedEditError(maxFileSize int64) error {
	return fmt.Errorf(
		"file exceeds the configured edit size limit of %d bytes; split the file or use a dedicated processing tool",
		maxFileSize,
	)
}

// replaceEditContent handles the core logic of finding and replacing a single occurrence of oldText.
func replaceEditContent(content []byte, oldText, newText string) ([]byte, error) {
	contentStr := string(content)

	if !strings.Contains(contentStr, oldText) {
		return nil, fmt.Errorf("old_text not found in file. Make sure it matches exactly")
	}

	count := strings.Count(contentStr, oldText)
	if count > 1 {
		return nil, fmt.Errorf("old_text appears %d times. Please provide more context to make it unique", count)
	}

	newContent := strings.Replace(contentStr, oldText, newText, 1)
	return []byte(newContent), nil
}

func readEditFile(sysFs fileSystem, path string, limit int64) ([]byte, error) {
	f, err := sysFs.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var reader io.Reader = f
	if limit > 0 && limit < int64(^uint64(0)>>1) {
		reader = io.LimitReader(f, limit+1)
	}
	return io.ReadAll(reader)
}
