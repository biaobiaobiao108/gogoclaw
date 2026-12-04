package routing

// Classifier evaluates a feature set and returns a complexity score in [0, 1].
// A higher score indicates a more complex task that benefits from a heavy model.
// The score is compared against the configured threshold: score >= threshold selects
// the primary (heavy) model; score < threshold selects the light model.
//
// Classifier is an interface so that future implementations (ML-based, embedding-based,
// or any other approach) can be swapped in without changing routing infrastructure.
type Classifier interface {
	Score(f Features) float64
}

// RuleClassifier scores structural signals without external calls. The score
// is capped at 1.0. With the default 0.35 threshold, code blocks, long prompts,
// and attachments route to the heavy model; tool activity alone usually does not.
type RuleClassifier struct{}

// Score computes the complexity score for the given feature set.
// The returned value is in [0, 1]. Attachments short-circuit to 1.0.
func (c *RuleClassifier) Score(f Features) float64 {
	// Hard gate: multi-modal inputs always require the heavy model.
	if f.HasAttachments {
		return 1.0
	}

	var score float64

	// Token estimate — primary verbosity signal
	switch {
	case f.TokenEstimate > 200:
		score += 0.35
	case f.TokenEstimate > 50:
		score += 0.15
	}

	// Fenced code blocks — strongest indicator of a coding/technical task
	if f.CodeBlockCount > 0 {
		score += 0.40
	}

	// Recent tool call density — indicates an ongoing agentic workflow
	switch {
	case f.RecentToolCalls > 3:
		score += 0.25
	case f.RecentToolCalls > 0:
		score += 0.10
	}

	// Conversation depth — accumulated context implies compound task
	if f.ConversationDepth > 10 {
		score += 0.10
	}

	// Cap at 1.0 to honor the [0, 1] contract even when multiple signals fire
	// simultaneously (e.g., long message + code block + tool chain = 1.10 raw).
	if score > 1.0 {
		score = 1.0
	}
	return score
}
