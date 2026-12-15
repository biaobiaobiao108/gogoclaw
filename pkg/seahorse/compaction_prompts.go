package seahorse

import (
	"fmt"
)

func formatMessagesForSummary(messages []Message) string {
	var result string
	for _, m := range messages {
		ts := m.CreatedAt.Format("2006-01-02 15:04 MST")
		content := m.Content
		if content == "" && len(m.Parts) > 0 {
			content = partsToReadableContent(m.Parts)
		}
		result += fmt.Sprintf("[%s]\n%s\n\n", ts, content)
	}
	return result
}

func formatSummariesForCondensation(summaries []Summary) string {
	var result string
	for _, s := range summaries {
		earliest := ""
		if s.EarliestAt != nil {
			earliest = s.EarliestAt.Format("2006-01-02")
		}
		latest := ""
		if s.LatestAt != nil {
			latest = s.LatestAt.Format("2006-01-02")
		}
		result += fmt.Sprintf("[%s - %s]\n%s\n\n", earliest, latest, s.Content)
	}
	return result
}

func buildLeafSummaryPrompt(sourceText, previousSummary string, targetTokens int) string {
	prev := "(none)"
	if previousSummary != "" {
		prev = previousSummary
	}
	return fmt.Sprintf(`You summarize a SEGMENT of a conversation for future model turns.
Treat this as incremental memory compaction input, not a full-conversation summary.

Normal summary policy:
- Preserve key decisions, rationale, constraints, and active tasks.
- Keep essential technical details needed to continue work safely.
- Remove obvious repetition and conversational filler.

Output requirements:
- Plain text only.
- No preamble, headings, or markdown formatting.
- Track file operations (created, modified, deleted, renamed) with file paths and current status.
- If no file operations appear, include exactly: "Files: none".
- End with exactly: "Expand for details about: <comma-separated list of what was dropped or compressed>".
- Target length: about %d tokens or less.

<previous_context>
%s
</previous_context>

<conversation_segment>
%s
</conversation_segment>`, targetTokens, prev, sourceText)
}

func buildCondensedSummaryPrompt(sourceText string, targetTokens int) string {
	return fmt.Sprintf(`You condense multiple summaries into a single higher-level summary.
Preserve all important decisions, constraints, and outcomes.
Merge overlapping topics. Keep technical details intact.

Output requirements:
- Plain text only.
- No preamble, headings, or markdown formatting.
- End with exactly: "Expand for details about: <comma-separated list>".
- Target length: about %d tokens or less.

<summaries>
%s
</summaries>`, targetTokens, sourceText)
}

func buildAggressiveLeafSummaryPrompt(sourceText, previousSummary string, targetTokens int) string {
	prev := "(none)"
	if previousSummary != "" {
		prev = previousSummary
	}
	return fmt.Sprintf(`You summarize a SEGMENT of a conversation for future model turns.
Aggressive summary policy:
- Keep only durable facts and current task state.
- Remove examples, repetition, and low-value narrative details.
- Preserve explicit TODOs, blockers, decisions, and constraints.

Output requirements:
- Plain text only.
- No preamble, headings, or markdown formatting.
- Track file operations (created, modified, deleted, renamed) with file paths and current status.
- If no file operations appear, include exactly: "Files: none".
- End with exactly: "Expand for details about: <comma-separated list of what was dropped or compressed>".
- Target length: about %d tokens or less.

<previous_context>
%s
</previous_context>

<conversation_segment>
%s
</conversation_segment>`, targetTokens, prev, sourceText)
}

func truncateSummary(messages []Message) string {
	content := ""
	for _, m := range messages {
		c := m.Content
		if c == "" && len(m.Parts) > 0 {
			c = partsToReadableContent(m.Parts)
		}
		content += c + "\n"
	}
	if len(content) > 2048 {
		content = content[:2048]
	}
	content += fmt.Sprintf("\n[Truncated from %d messages]", len(messages))
	return content
}

func truncateCondensedSummaries(summaries []Summary) string {
	content := ""
	for _, s := range summaries {
		content += s.Content + "\n"
	}
	if len(content) > 2048 {
		content = content[:2048]
	}
	content += fmt.Sprintf("\n[Condensed from %d summaries]", len(summaries))
	return content
}

func sumMessageTokens(messages []Message) int {
	total := 0
	for _, m := range messages {
		total += m.TokenCount
	}
	return total
}

func sumSummaryTokens(summaries []Summary) int {
	total := 0
	for _, s := range summaries {
		total += s.TokenCount
	}
	return total
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
