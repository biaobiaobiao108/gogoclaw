package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/common"
)

// ProbeModel checks Gemini's model-list endpoint with the provider's API key
// header and custom headers.
func (p *GeminiProvider) ProbeModel(ctx context.Context, model string, client *http.Client) error {
	if p.apiBase == "" {
		return fmt.Errorf("API base not configured")
	}
	if client == nil {
		client = p.httpClient
	}
	headers := make(map[string]string, len(p.customHeaders)+2)
	if p.apiKey != "" {
		headers["X-Goog-Api-Key"] = p.apiKey
	}
	if p.userAgent != "" {
		headers["User-Agent"] = p.userAgent
	}
	for key, value := range p.customHeaders {
		if strings.TrimSpace(key) != "" {
			headers[key] = value
		}
	}
	return common.ProbeModelList(
		ctx,
		client,
		p.apiBase+"/models",
		headers,
		normalizeGeminiModel(model),
		common.ParseGeminiModelIDs,
	)
}
