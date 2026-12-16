package common

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/limitedio"
)

const maxModelProbeResponseBytes = 4 << 20

// ProbeModelList verifies credentials and model availability with a provider's
// read-only model-list endpoint. The caller supplies protocol-specific headers
// and response parsing so authentication stays aligned with normal requests.
func ProbeModelList(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	headers map[string]string,
	modelID string,
	parse func([]byte) ([]string, error),
) error {
	return ProbeModelListMatch(ctx, client, endpoint, headers, modelID, parse, ModelIDMatches)
}

// ProbeModelListMatch is ProbeModelList with protocol-specific model ID
// normalization, such as Ollama's implicit :latest tag.
func ProbeModelListMatch(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	headers map[string]string,
	modelID string,
	parse func([]byte) ([]string, error),
	match func(candidate, modelID string) bool,
) error {
	if client == nil {
		return fmt.Errorf("HTTP client is required")
	}
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return fmt.Errorf("model is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("creating model probe request: %w", err)
	}
	for key, value := range headers {
		if strings.TrimSpace(key) == "" {
			continue
		}
		req.Header.Set(key, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("sending model probe request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return HandleErrorResponse(resp, endpoint)
	}

	body, err := limitedio.ReadAllLimited(resp.Body, maxModelProbeResponseBytes)
	if err != nil {
		return fmt.Errorf("reading model probe response: %w", err)
	}
	models, err := parse(body)
	if err != nil {
		return fmt.Errorf("decoding model probe response: %w", err)
	}
	for _, candidate := range models {
		candidate = strings.TrimSpace(candidate)
		if match(candidate, modelID) {
			return nil
		}
	}
	return fmt.Errorf("model %q is not available from the configured provider", modelID)
}

// ModelIDMatches handles exact IDs and Gemini's optional models/ prefix.
func ModelIDMatches(candidate, modelID string) bool {
	if strings.EqualFold(candidate, modelID) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(candidate), "models/") &&
		strings.EqualFold(candidate[7:], modelID)
}

// ParseOpenAICompatibleModelIDs parses both the standard data envelope and
// the bare-array form used by a few compatible gateways.
func ParseOpenAICompatibleModelIDs(body []byte) ([]string, error) {
	var envelope struct {
		Data []modelListItem `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err == nil && envelope.Data != nil {
		return modelIDs(envelope.Data), nil
	}
	var items []modelListItem
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, err
	}
	return modelIDs(items), nil
}

// ParseOllamaModelIDs parses /api/tags responses.
func ParseOllamaModelIDs(body []byte) ([]string, error) {
	var response struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(response.Models))
	for _, model := range response.Models {
		id := strings.TrimSpace(model.Name)
		if id == "" {
			id = strings.TrimSpace(model.Model)
		}
		if id != "" {
			result = append(result, id)
		}
	}
	return result, nil
}

// ParseNearAIModelIDs parses the provider's /model/list response.
func ParseNearAIModelIDs(body []byte) ([]string, error) {
	var response struct {
		Models []struct {
			ModelID string `json:"modelId"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(response.Models))
	for _, model := range response.Models {
		if id := strings.TrimSpace(model.ModelID); id != "" {
			result = append(result, id)
		}
	}
	return result, nil
}

// ParseGeminiModelIDs parses Gemini's models[].name response.
func ParseGeminiModelIDs(body []byte) ([]string, error) {
	var response struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(response.Models))
	for _, model := range response.Models {
		if name := strings.TrimSpace(model.Name); name != "" {
			result = append(result, name)
		}
	}
	return result, nil
}

// OllamaModelMatches preserves Ollama's implicit :latest tag semantics.
func OllamaModelMatches(candidate, want string) bool {
	candidate = strings.TrimSpace(candidate)
	want = strings.TrimSpace(want)
	if candidate == "" || want == "" {
		return false
	}
	candidateBase, candidateTag, _ := strings.Cut(candidate, ":")
	wantBase, wantTag, _ := strings.Cut(want, ":")
	candidateBase = strings.TrimSpace(candidateBase)
	wantBase = strings.TrimSpace(wantBase)
	if candidateBase == "" || wantBase == "" {
		return false
	}
	if strings.TrimSpace(candidateTag) == "" {
		candidateTag = "latest"
	}
	if strings.TrimSpace(wantTag) == "" {
		wantTag = "latest"
	}
	return strings.EqualFold(candidateBase, wantBase) &&
		strings.EqualFold(strings.TrimSpace(candidateTag), strings.TrimSpace(wantTag))
}

type modelListItem struct {
	ID string `json:"id"`
}

func modelIDs(items []modelListItem) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		if id := strings.TrimSpace(item.ID); id != "" {
			result = append(result, id)
		}
	}
	return result
}
