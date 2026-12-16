package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGeminiProbeModelUsesGoogleAPIKeyHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models" {
			t.Fatalf("path = %q, want /v1beta/models", r.URL.Path)
		}
		if got := r.Header.Get("X-Goog-Api-Key"); got != "gemini-key" {
			t.Fatalf("X-Goog-Api-Key = %q", got)
		}
		if got := r.Header.Get("X-Audit"); got != "enabled" {
			t.Fatalf("X-Audit = %q, want enabled", got)
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"models/gemini-test"}]}`))
	}))
	defer server.Close()

	provider := NewGeminiProvider(
		"gemini-key",
		server.URL+"/v1beta",
		"",
		"test-agent",
		5,
		nil,
		map[string]string{"X-Audit": "enabled"},
	)
	if err := provider.ProbeModel(t.Context(), "gemini-test", nil); err != nil {
		t.Fatalf("ProbeModel() error = %v", err)
	}
}
