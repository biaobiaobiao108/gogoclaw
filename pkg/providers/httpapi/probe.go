package httpapi

import (
	"context"
	"net/http"
)

// ProbeModel delegates connectivity checks to the OpenAI-compatible provider.
func (p *HTTPProvider) ProbeModel(ctx context.Context, model string, client *http.Client) error {
	return p.delegate.ProbeModel(ctx, model, client)
}
