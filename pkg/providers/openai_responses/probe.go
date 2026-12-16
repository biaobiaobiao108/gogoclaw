package openairesponses

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/common"
)

// ProbeModel verifies the Responses API credentials and model availability
// through the shared OpenAI model-list endpoint.
func (p *Provider) ProbeModel(ctx context.Context, model string, client *http.Client) error {
	if p.apiKey == "" {
		return fmt.Errorf("API key not configured")
	}
	if p.apiBase == "" {
		return fmt.Errorf("API base not configured")
	}
	if client == nil {
		client = p.httpClient
	}

	headers := make(map[string]string, len(p.customHeaders)+3)
	headers["Authorization"] = "Bearer " + p.apiKey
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
		model,
		common.ParseOpenAICompatibleModelIDs,
	)
}
