package azure

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/common"
)

// ProbeModel checks Azure's OpenAI-compatible v1 model-list endpoint using the
// configured API key or Entra ID token source.
func (p *Provider) ProbeModel(ctx context.Context, model string, client *http.Client) error {
	if p.apiBase == "" {
		return fmt.Errorf("Azure API base not configured")
	}
	endpoint, err := url.JoinPath(p.apiBase, "openai/v1/models")
	if err != nil {
		return fmt.Errorf("building Azure model-list URL: %w", err)
	}
	token := p.apiKey
	if p.tokenSource != nil {
		token, err = p.tokenSource(ctx)
		if err != nil {
			return fmt.Errorf("acquiring azure identity token: %w", err)
		}
	}
	if token == "" {
		return fmt.Errorf("Azure authentication is not configured")
	}
	if client == nil {
		client = p.httpClient
	}
	headers := map[string]string{"Authorization": "Bearer " + token}
	if p.userAgent != "" {
		headers["User-Agent"] = p.userAgent
	}
	return common.ProbeModelList(
		ctx,
		client,
		endpoint,
		headers,
		model,
		common.ParseOpenAICompatibleModelIDs,
	)
}
