package memory

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

type chatProjectScanner interface {
	Scan(dest ...any) error
}

func scanChatProject(scanner chatProjectScanner) (ChatProject, error) {
	var project ChatProject
	var created, updated int64
	if err := scanner.Scan(&project.ID, &project.Name, &project.Instructions, &created, &updated,
		&project.SessionCount, &project.FileCount); err != nil {
		return ChatProject{}, err
	}
	project.CreatedAt = time.Unix(0, created)
	project.UpdatedAt = time.Unix(0, updated)
	return project, nil
}

func scanChatProjectFile(scanner chatProjectScanner) (ChatProjectFile, error) {
	var file ChatProjectFile
	var created, indexed int64
	if err := scanner.Scan(&file.ID, &file.ProjectID, &file.OriginalName, &file.StoredName, &file.ContentType,
		&file.SizeBytes, &file.Status, &file.Error, &created, &indexed); err != nil {
		return ChatProjectFile{}, err
	}
	file.CreatedAt = time.Unix(0, created)
	if indexed > 0 {
		file.IndexedAt = time.Unix(0, indexed)
	}
	return file, nil
}

func scanChatProjectChunkMatch(scanner chatProjectScanner) (ChatProjectChunkMatch, error) {
	var match ChatProjectChunkMatch
	if err := scanner.Scan(&match.ChunkID, &match.FileID, &match.ProjectID, &match.Filename, &match.Ordinal,
		&match.Locator, &match.Content, &match.TokenCount, &match.Rank); err != nil {
		return ChatProjectChunkMatch{}, fmt.Errorf("memory: scan project chunk match: %w", err)
	}
	return match, nil
}

func chatProjectFTSQuery(query string) string {
	const maxTerms = 48
	escaped := make([]string, 0, maxTerms)
	seen := make(map[string]bool)
	appendTerm := func(term string) {
		if len(escaped) < maxTerms && !seen[term] {
			seen[term] = true
			escaped = append(escaped, `"`+term+`"`)
		}
	}
	isCJK := func(r rune) bool {
		return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
	}
	for _, word := range strings.FieldsFunc(query, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	}) {
		runes := []rune(word)
		for start := 0; start < len(runes) && len(escaped) < maxTerms; {
			cjk := isCJK(runes[start])
			end := start + 1
			for end < len(runes) && isCJK(runes[end]) == cjk {
				end++
			}
			if end-start >= 3 {
				if cjk {
					for i := start; i+3 <= end && len(escaped) < maxTerms; i++ {
						appendTerm(string(runes[i : i+3]))
					}
				} else {
					appendTerm(string(runes[start:end]))
				}
			}
			start = end
		}
		if len(escaped) == maxTerms {
			break
		}
	}
	return strings.Join(escaped, " OR ")
}

func isChatProjectNameConflict(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") && strings.Contains(message, "chat_projects.name")
}

func timeToNanos(value time.Time) int64 {
	if value.IsZero() {
		return 0
	}
	return value.UnixNano()
}
