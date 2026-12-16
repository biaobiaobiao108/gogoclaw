package openai_compat

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeModelUsesConfiguredHeadersAndModelList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("path = %q, want /v1/models", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Token custom-auth" {
			t.Fatalf("Authorization = %q, want custom header override", got)
		}
		if got := r.Header.Get("X-Audit"); got != "enabled" {
			t.Fatalf("X-Audit = %q, want enabled", got)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"probe-model"}]}`))
	}))
	defer server.Close()

	provider := NewProvider(
		"api-key",
		server.URL+"/v1",
		"",
		WithCustomHeaders(map[string]string{
			"Authorization": "Token custom-auth",
			"X-Audit":       "enabled",
		}),
	)
	if err := provider.ProbeModel(t.Context(), "probe-model", nil); err != nil {
		t.Fatalf("ProbeModel() error = %v", err)
	}
	if err := provider.ProbeModel(t.Context(), "missing-model", nil); err == nil {
		t.Fatal("ProbeModel() succeeded for a model missing from the upstream list")
	}
}

func TestProbeModelOllamaMatchesLatestTag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Fatalf("path = %q, want /api/tags", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"llama3:latest"}]}`))
	}))
	defer server.Close()

	provider := NewProvider("", server.URL+"/v1", "", WithProviderName("ollama"))
	if err := provider.ProbeModel(t.Context(), "llama3", nil); err != nil {
		t.Fatalf("ProbeModel() error = %v", err)
	}
}
