package openai_compat

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/common"
)

// ProbeModel checks the provider's model-list endpoint using the same API key,
// custom headers, proxy client, and model-prefix rules as normal requests.
func (p *Provider) ProbeModel(ctx context.Context, model string, client *http.Client) error {
	if strings.TrimSpace(p.apiBase) == "" {
		return fmt.Errorf("API base not configured")
	}
	if client == nil {
		client = p.httpClient
	}

	model = normalizeModel(model, p.apiBase)
	endpoint := p.apiBase + "/models"
	parse := common.ParseOpenAICompatibleModelIDs
	match := common.ModelIDMatches
	switch p.providerName {
	case "ollama":
		root := strings.TrimSuffix(p.apiBase, "/v1")
		endpoint = strings.TrimRight(root, "/") + "/api/tags"
		parse = common.ParseOllamaModelIDs
		match = common.OllamaModelMatches
	case "nearai":
		endpoint = p.apiBase + "/model/list"
		parse = common.ParseNearAIModelIDs
	}

	headers := make(map[string]string, len(p.customHeaders)+2)
	if p.userAgent != "" {
		headers["User-Agent"] = p.userAgent
	}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	for key, value := range p.customHeaders {
		if strings.TrimSpace(key) != "" {
			headers[key] = value
		}
	}
	return common.ProbeModelListMatch(ctx, client, endpoint, headers, model, parse, match)
}
