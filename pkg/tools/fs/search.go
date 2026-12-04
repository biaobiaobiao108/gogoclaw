package fstools

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	defaultSearchMaxResults   = 50
	maxSearchMaxResults       = 200
	defaultSearchMaxChars     = 20_000
	maxSearchMaxChars         = 50_000
	maxSearchFileBytes        = 8 * 1024 * 1024
	maxSearchScannedBytes     = 256 * 1024 * 1024
	maxSearchVisitedFiles     = 20_000
	maxSearchPatternLength    = 512
	maxSearchContextLineCount = 5
)

var skippedSearchDirs = map[string]struct{}{
	".git":         {},
	".cache":       {},
	".venv":        {},
	"node_modules": {},
	"__pycache__":  {},
}

// SearchFilesTool performs bounded regex searches inside the workspace without
// depending on shell utilities such as grep or ripgrep.
type SearchFilesTool struct {
	workspace  string
	restrict   bool
	allowPaths []*regexp.Regexp
}

func NewSearchFilesTool(workspace string, restrict bool, allowPaths ...[]*regexp.Regexp) *SearchFilesTool {
	var patterns []*regexp.Regexp
	if len(allowPaths) > 0 {
		patterns = allowPaths[0]
	}
	return &SearchFilesTool{workspace: workspace, restrict: restrict, allowPaths: patterns}
}

func (t *SearchFilesTool) Name() string { return "search_files" }

func (t *SearchFilesTool) Policy() ToolPolicy { return RetrievalPolicy() }

func (t *SearchFilesTool) Description() string {
	return "Search text files inside the workspace or an explicitly allowed path using a Go regular expression. Supports filename globs, context lines, result limits, and case-insensitive matching by default. The search is bounded by file count, file size, and total bytes scanned."
}

func (t *SearchFilesTool) Parameters() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{
				"type":        "string",
				"description": "File or directory to search. Relative paths are resolved from the workspace.",
				"default":     ".",
			},
			"query": map[string]any{
				"type":        "string",
				"description": "Regular expression to match against each text line. Use literal=true to treat it as plain text.",
			},
			"glob": map[string]any{
				"type":        "string",
				"description": "Optional filename glob such as *.go, README.md, or docs/**/*.md. Supports *, **, and ?.",
			},
			"literal": map[string]any{
				"type":        "boolean",
				"description": "Treat query as literal text instead of a regular expression.",
				"default":     false,
			},
			"case_sensitive": map[string]any{
				"type":        "boolean",
				"description": "Match case-sensitively. Defaults to false.",
				"default":     false,
			},
			"context_lines": map[string]any{
				"type":        "integer",
				"description": "Number of context lines before and after each match, from 0 to 5. Defaults to 0.",
				"default":     0,
			},
			"max_results": map[string]any{
				"type":        "integer",
				"description": "Maximum matching lines to return, from 1 to 200. Defaults to 50.",
				"default":     defaultSearchMaxResults,
			},
			"max_chars": map[string]any{
				"type":        "integer",
				"description": "Maximum output characters, from 1000 to 50000. Defaults to 20000.",
				"default":     defaultSearchMaxChars,
			},
		},
		"required": []string{"query"},
	}
}

type searchLineRange struct {
	start int
	end   int
}

func (t *SearchFilesTool) Execute(ctx context.Context, args map[string]any) *ToolResult {
	pathValue, _ := args["path"].(string)
	if strings.TrimSpace(pathValue) == "" {
		pathValue = "."
	}
	query, _ := args["query"].(string)
	if strings.TrimSpace(query) == "" {
		return ErrorResult("query is required")
	}
	displayQuery := query
	if utf8.RuneCountInString(query) > maxSearchPatternLength {
		return ErrorResult(fmt.Sprintf("query exceeds %d characters", maxSearchPatternLength))
	}
	if literal, _ := args["literal"].(bool); literal {
		query = regexp.QuoteMeta(query)
	}
	caseSensitive, _ := args["case_sensitive"].(bool)
	if !caseSensitive {
		query = "(?i)" + query
	}
	re, err := regexp.Compile(query)
	if err != nil {
		return ErrorResult(fmt.Sprintf("invalid query: %v", err))
	}

	contextLines64, err := getInt64Arg(args, "context_lines", 0)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if contextLines64 < 0 {
		contextLines64 = 0
	}
	if contextLines64 > maxSearchContextLineCount {
		contextLines64 = maxSearchContextLineCount
	}
	maxResults64, err := getInt64Arg(args, "max_results", defaultSearchMaxResults)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if maxResults64 < 1 {
		maxResults64 = 1
	}
	if maxResults64 > maxSearchMaxResults {
		maxResults64 = maxSearchMaxResults
	}
	maxChars64, err := getInt64Arg(args, "max_chars", defaultSearchMaxChars)
	if err != nil {
		return ErrorResult(err.Error())
	}
	if maxChars64 < 1000 {
		maxChars64 = 1000
	}
	if maxChars64 > maxSearchMaxChars {
		maxChars64 = maxSearchMaxChars
	}

	globValue, _ := args["glob"].(string)
	globValue = filepath.ToSlash(strings.TrimSpace(globValue))
	var globRe *regexp.Regexp
	if globValue != "" {
		globRe, err = compileSearchGlob(globValue)
		if err != nil {
			return ErrorResult(fmt.Sprintf("invalid glob: %v", err))
		}
	}

	root, err := validatePathWithAllowPaths(pathValue, t.workspace, t.restrict, t.allowPaths)
	if err != nil {
		return ErrorResult(fmt.Sprintf("invalid path: %v", err))
	}
	if _, err := os.Stat(root); err != nil {
		return ErrorResult(fmt.Sprintf("path not found: %v", err))
	}

	absWorkspace, _ := filepath.Abs(t.workspace)
	var output strings.Builder
	outputChars := 0
	matchCount := 0
	matchedFiles := 0
	visitedFiles := 0
	scannedBytes := int64(0)
	skippedLarge := 0
	skippedBinary := 0
	truncated := false
	contentBudget := int(maxChars64) - 256

	walkErr := filepath.WalkDir(root, func(current string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if current == root {
				return walkErr
			}
			return nil
		}
		if entry.IsDir() {
			if current != root {
				if _, skip := skippedSearchDirs[entry.Name()]; skip {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if visitedFiles >= maxSearchVisitedFiles {
			truncated = true
			return fs.SkipAll
		}
		visitedFiles++

		displayPath := current
		if rel, relErr := filepath.Rel(absWorkspace, current); relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			displayPath = filepath.ToSlash(rel)
		}
		if globRe != nil && !globMatches(globRe, globValue, displayPath) {
			return nil
		}

		resolved, pathErr := validatePathWithAllowPaths(current, t.workspace, t.restrict, t.allowPaths)
		if pathErr != nil {
			return nil
		}
		fileInfo, statErr := os.Stat(resolved)
		if statErr != nil || !fileInfo.Mode().IsRegular() {
			return nil
		}
		if fileInfo.Size() > maxSearchFileBytes {
			skippedLarge++
			return nil
		}
		if scannedBytes+fileInfo.Size() > maxSearchScannedBytes {
			truncated = true
			return fs.SkipAll
		}
		data, readErr := os.ReadFile(resolved)
		if readErr != nil {
			return nil
		}
		scannedBytes += int64(len(data))
		probe := data
		if len(probe) > 8192 {
			probe = probe[:8192]
		}
		if bytes.IndexByte(probe, 0) >= 0 {
			skippedBinary++
			return nil
		}

		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		matchedLines := make(map[int]struct{})
		remainingResults := int(maxResults64) - matchCount
		for index, line := range lines {
			line = strings.TrimSuffix(line, "\r")
			if !re.MatchString(line) {
				continue
			}
			if len(matchedLines) >= remainingResults {
				truncated = true
				break
			}
			matchedLines[index] = struct{}{}
		}
		if len(matchedLines) == 0 {
			return nil
		}
		block := formatSearchMatchBlock(displayPath, lines, matchedLines, int(contextLines64))
		blockChars := utf8.RuneCountInString(block)
		if outputChars > 0 && outputChars+blockChars > contentBudget {
			truncated = true
			return fs.SkipAll
		}
		if outputChars == 0 && blockChars > contentBudget {
			block = truncateSearchBlock(block, contentBudget)
			blockChars = utf8.RuneCountInString(block)
			truncated = true
		}
		output.WriteString(block)
		outputChars += blockChars
		matchCount += len(matchedLines)
		matchedFiles++
		if matchCount >= int(maxResults64) {
			truncated = true
			return fs.SkipAll
		}
		return nil
	})
	if walkErr != nil {
		return ErrorResult(fmt.Sprintf("search failed: %v", walkErr))
	}

	if matchCount == 0 {
		message := fmt.Sprintf("No matches for %q.", displayQuery)
		if truncated {
			message = fmt.Sprintf("No matches for %q before the search or output limit was reached.", displayQuery)
		}
		if skippedLarge > 0 || skippedBinary > 0 {
			message += fmt.Sprintf(" Skipped %d file(s) over %d bytes and %d binary file(s).", skippedLarge, maxSearchFileBytes, skippedBinary)
		}
		return NewToolResult(message)
	}
	var result strings.Builder
	fmt.Fprintf(&result, "Found %d matching line(s) in %d file(s) after checking %d file(s).", matchCount, matchedFiles, visitedFiles)
	if truncated {
		result.WriteString(" Results are truncated; narrow the path, glob, or query.")
	}
	if skippedLarge > 0 || skippedBinary > 0 {
		fmt.Fprintf(&result, " Skipped %d file(s) over %d bytes and %d binary file(s).", skippedLarge, maxSearchFileBytes, skippedBinary)
	}
	result.WriteString("\n\n")
	result.WriteString(output.String())
	return NewToolResult(result.String())
}

func compileSearchGlob(pattern string) (*regexp.Regexp, error) {
	pattern = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(pattern)), "./")
	if pattern == "" {
		return nil, nil
	}
	var expression strings.Builder
	expression.WriteString("^")
	for index := 0; index < len(pattern); {
		switch pattern[index] {
		case '*':
			if index+2 < len(pattern) && pattern[index+1] == '*' && pattern[index+2] == '/' {
				expression.WriteString("(?:.*/)?")
				index += 3
			} else if index+1 < len(pattern) && pattern[index+1] == '*' {
				expression.WriteString(".*")
				index += 2
			} else {
				expression.WriteString("[^/]*")
				index++
			}
		case '?':
			expression.WriteString("[^/]")
			index++
		default:
			r, size := utf8.DecodeRuneInString(pattern[index:])
			expression.WriteString(regexp.QuoteMeta(string(r)))
			index += size
		}
	}
	expression.WriteString("$")
	return regexp.Compile(expression.String())
}

func globMatches(globRe *regexp.Regexp, pattern, displayPath string) bool {
	displayPath = filepath.ToSlash(displayPath)
	if globRe.MatchString(displayPath) {
		return true
	}
	return !strings.Contains(pattern, "/") && globRe.MatchString(pathpkg.Base(displayPath))
}

func formatSearchMatchBlock(path string, lines []string, matchedLines map[int]struct{}, contextLines int) string {
	ranges := make([]searchLineRange, 0, len(matchedLines))
	for index := range lines {
		if _, matched := matchedLines[index]; !matched {
			continue
		}
		start := index - contextLines
		if start < 0 {
			start = 0
		}
		end := index + contextLines + 1
		if end > len(lines) {
			end = len(lines)
		}
		if len(ranges) > 0 && start <= ranges[len(ranges)-1].end {
			if end > ranges[len(ranges)-1].end {
				ranges[len(ranges)-1].end = end
			}
			continue
		}
		ranges = append(ranges, searchLineRange{start: start, end: end})
	}

	var block strings.Builder
	block.WriteString(path)
	block.WriteByte('\n')
	for _, lineRange := range ranges {
		for index := lineRange.start; index < lineRange.end; index++ {
			marker := " "
			if _, matched := matchedLines[index]; matched {
				marker = ">"
			}
			fmt.Fprintf(&block, "  %s %d | %s\n", marker, index+1, lines[index])
		}
		block.WriteByte('\n')
	}
	return block.String()
}

func truncateSearchBlock(block string, maxChars int) string {
	runes := []rune(block)
	if len(runes) <= maxChars {
		return block
	}
	suffix := "\n[Output truncated.]\n"
	limit := maxChars - len([]rune(suffix))
	if limit < 0 {
		limit = 0
	}
	return string(runes[:limit]) + suffix
}
