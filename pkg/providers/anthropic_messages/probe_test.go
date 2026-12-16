package anthropicmessages

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeModelUsesAnthropicAuthentication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("path = %q, want /v1/models", r.URL.Path)
		}
		if got := r.Header.Get("X-API-Key"); got != "anthropic-key" {
			t.Fatalf("X-API-Key = %q", got)
		}
		if got := r.Header.Get("Anthropic-Version"); got != defaultAPIVersion {
			t.Fatalf("Anthropic-Version = %q, want %q", got, defaultAPIVersion)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Fatalf("Authorization = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"claude-test"}]}`))
	}))
	defer server.Close()

	provider := NewProviderWithTimeout("anthropic-key", server.URL+"/v1", "test-agent", 5)
	if err := provider.ProbeModel(t.Context(), "claude-test", nil); err != nil {
		t.Fatalf("ProbeModel() error = %v", err)
	}
}
