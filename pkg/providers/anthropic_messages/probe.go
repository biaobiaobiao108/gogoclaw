package anthropicmessages

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/common"
)

// ProbeModel checks the native Anthropic model-list endpoint with the same
// authentication headers used by message requests.
func (p *Provider) ProbeModel(ctx context.Context, model string, client *http.Client) error {
	if strings.TrimSpace(p.apiKey) == "" {
		return fmt.Errorf("API key not configured")
	}
	if client == nil {
		client = p.httpClient
	}
	endpoint, err := url.JoinPath(p.apiBase, "models")
	if err != nil {
		return fmt.Errorf("building Anthropic model-list URL: %w", err)
	}
	headers := map[string]string{
		"X-API-Key":         p.apiKey,
		"Anthropic-Version": defaultAPIVersion,
	}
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
