package openairesponses

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeModelUsesOpenAICompatibleAuthentication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("path = %q, want /v1/models", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer responses-key" {
			t.Fatalf("Authorization = %q", got)
		}
		if got := r.Header.Get("X-Audit"); got != "enabled" {
			t.Fatalf("X-Audit = %q, want enabled", got)
		}
		_, _ = w.Write([]byte(`[{"id":"gpt-test"}]`))
	}))
	defer server.Close()

	provider := NewProvider(
		"responses-key",
		server.URL+"/v1",
		"",
		"test-agent",
		5,
		nil,
		map[string]string{"X-Audit": "enabled"},
	)
	if err := provider.ProbeModel(t.Context(), "gpt-test", nil); err != nil {
		t.Fatalf("ProbeModel() error = %v", err)
	}
}
