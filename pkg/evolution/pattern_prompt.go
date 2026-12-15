package evolution

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

func buildPatternClusterPrompt(workspace string, tasks []LearningRecord, existing []LearningRecord) string {
	type taskPayload struct {
		ID                 string `json:"id"`
		Summary            string `json:"summary"`
		FinalOutputExcerpt string `json:"final_output_excerpt,omitempty"`
		Success            *bool  `json:"success,omitempty"`
	}
	type patternPayload struct {
		Label   string `json:"label"`
		Summary string `json:"summary"`
	}
	payload := struct {
		Instruction      string           `json:"instruction"`
		ExistingPatterns []patternPayload `json:"existing_patterns,omitempty"`
		Tasks            []taskPayload    `json:"tasks"`
	}{
		Instruction: "Group tasks that have the same reusable task meaning. Use existing pattern labels when they fit. Labels must be lowercase hyphenated and must not include concrete values.",
	}
	promptPatterns := append([]LearningRecord(nil), existing...)
	sort.SliceStable(promptPatterns, func(i, j int) bool {
		return promptPatterns[i].CreatedAt.After(promptPatterns[j].CreatedAt)
	})
	for _, pattern := range promptPatterns {
		if pattern.WorkspaceID != workspace {
			continue
		}
		if strings.TrimSpace(pattern.Label) == "" {
			continue
		}
		payload.ExistingPatterns = append(payload.ExistingPatterns, patternPayload{
			Label:   strings.TrimSpace(pattern.Label),
			Summary: summarizeText(pattern.Summary, 160),
		})
		if len(payload.ExistingPatterns) >= maxColdPathEvidence {
			break
		}
	}
	for _, task := range tasks {
		payload.Tasks = append(payload.Tasks, taskPayload{
			ID:                 task.ID,
			Summary:            summarizeText(task.Summary, 160),
			FinalOutputExcerpt: summarizeText(task.FinalOutput, 800),
			Success:            task.Success,
		})
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf("tasks: %d", len(tasks))
	}
	return string(data)
}

func buildPatternFromCluster(
	workspace, label, summary, reason string,
	tasks []LearningRecord,
	existing LearningRecord,
	now time.Time,
) LearningRecord {
	taskIDs := append([]string(nil), existing.TaskRecordIDs...)
	taskIDs = appendUniqueStrings(taskIDs, collectRecordIDs(tasks)...)
	if summary = strings.TrimSpace(summary); summary == "" {
		summary = labelSummary(label)
	}
	pattern := existing
	if strings.TrimSpace(pattern.ID) == "" {
		pattern = LearningRecord{
			ID:          stableRuleID(workspace, label),
			Kind:        RecordKindPattern,
			WorkspaceID: workspace,
			CreatedAt:   now,
			Status:      RecordStatus("ready"),
		}
	} else {
		updatedAt := now
		pattern.UpdatedAt = &updatedAt
	}
	pattern.Label = label
	pattern.Summary = summary
	pattern.TaskRecordIDs = taskIDs
	pattern.ClusterReason = strings.TrimSpace(reason)
	pattern.Status = RecordStatus("ready")
	pattern.Source = nil
	pattern.SourceRecordIDs = nil
	pattern.EventCount = 0
	pattern.SuccessRate = 0
	pattern.MaturityScore = 0
	pattern.WinningPath = nil
	pattern.LateAddedSkills = nil
	pattern.FinalSnapshotTrigger = ""
	pattern.MatchedSkillNames = nil
	return pattern
}

func patternsByLabel(patterns []LearningRecord, workspace string) map[string]LearningRecord {
	out := make(map[string]LearningRecord, len(patterns))
	for _, pattern := range patterns {
		if pattern.WorkspaceID != workspace {
			continue
		}
		label := strings.TrimSpace(pattern.Label)
		if label == "" {
			label = validSkillNameOrEmpty(pattern.Summary)
		}
		if label == "" {
			continue
		}
		out[label] = pattern
	}
	return out
}

func heuristicClusterLabel(record LearningRecord) string {
	if label := heuristicASCIIClusterLabel(record.Summary); label != "" {
		return label
	}
	if normalized := normalizeUnicodeTaskSummary(record.Summary); normalized != "" {
		return hashedTaskLabel(normalized)
	}
	return ""
}

func heuristicClusterKey(record LearningRecord) string {
	if label := heuristicASCIIClusterLabel(record.Summary); label != "" {
		return "ascii:" + label
	}
	if normalized := normalizeUnicodeTaskSummary(record.Summary); normalized != "" {
		return "unicode:" + hashedTaskLabel(normalized)
	}
	return ""
}

func heuristicClusterLabelForGroup(key string, cluster []LearningRecord) string {
	if strings.HasPrefix(key, "ascii:") || strings.HasPrefix(key, "unicode:") {
		return strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(key, "ascii:"), "unicode:"))
	}
	for _, record := range cluster {
		if label := heuristicClusterLabel(record); label != "" {
			return label
		}
	}
	return ""
}

func heuristicClusterSummary(label string, cluster []LearningRecord) string {
	for _, record := range cluster {
		if summary := strings.TrimSpace(record.Summary); summary != "" {
			return summary
		}
	}
	return labelSummary(label)
}

func heuristicASCIIClusterLabel(summary string) string {
	tokens := tokenizeForEvolution(summary)
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if isNumericToken(token) {
			continue
		}
		out = append(out, token)
		if len(out) >= 5 {
			break
		}
	}
	return validSkillNameOrEmpty(strings.Join(out, "-"))
}

func normalizeUnicodeTaskSummary(summary string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(summary)) {
		if unicode.IsDigit(r) || unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func hashedTaskLabel(value string) string {
	sum := sha1.Sum([]byte(value))
	return "task-" + hex.EncodeToString(sum[:4])
}

func labelSummary(label string) string {
	label = strings.ReplaceAll(strings.TrimSpace(label), "-", " ")
	if label == "" {
		return "Learned task pattern."
	}
	return strings.ToUpper(label[:1]) + label[1:] + "."
}
