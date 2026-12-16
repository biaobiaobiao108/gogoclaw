//go:build bedrock

package bedrock

import (
	"context"
	"net/http"
)

// ProbeModel uses a one-token Converse request because Bedrock Runtime does
// not expose model discovery. This verifies credentials, endpoint access, and
// model entitlement through the same client used by normal conversations.
func (p *Provider) ProbeModel(ctx context.Context, model string, _ *http.Client) error {
	_, err := p.Chat(
		ctx,
		[]Message{{Role: "user", Content: "Reply with OK."}},
		nil,
		model,
		map[string]any{"max_tokens": 1},
	)
	return err
}
