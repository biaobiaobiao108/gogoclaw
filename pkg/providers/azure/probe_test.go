package azure

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeModelUsesTokenSource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/openai/v1/models" {
			t.Errorf("path = %q, want /openai/v1/models", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer entra-token" {
			t.Errorf("Authorization = %q, want Bearer entra-token", got)
			http.Error(w, "unexpected auth", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o"}]}`))
	}))
	defer server.Close()

	provider := NewProviderWithTokenSource(server.URL, "", "", func(context.Context) (string, error) {
		return "entra-token", nil
	})
	if err := provider.ProbeModel(context.Background(), "gpt-4o", server.Client()); err != nil {
		t.Fatalf("ProbeModel() error = %v", err)
	}
}
