package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

func TestHandleTestModelPerformsRealNetworkProbe(t *testing.T) {
	configPath, cleanup := setupModelTestEnv(t)
	defer cleanup()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer saved-key" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"saved-model"}]}`))
	}))
	defer server.Close()

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	cfg.ModelList = []*config.ModelConfig{{
		ModelName: "saved",
		Provider:  "openai",
		Model:     "saved-model",
		APIBase:   server.URL + "/v1",
		APIKeys:   config.SimpleSecureStrings("saved-key"),
	}}
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}

	h := NewHandler(configPath)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/models/0/test", nil))

	var response struct {
		Success bool   `json:"success"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if rec.Code != http.StatusOK || !response.Success || response.Status != modelStatusAvailable {
		t.Fatalf("status=%d response=%+v, want successful active probe", rec.Code, response)
	}
}

func TestHandleTestModelDoesNotReportUnauthorizedAsSuccess(t *testing.T) {
	configPath, cleanup := setupModelTestEnv(t)
	defer cleanup()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "invalid api key wrong-key header-secret", http.StatusUnauthorized)
	}))
	defer server.Close()

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	cfg.ModelList = []*config.ModelConfig{{
		ModelName: "saved",
		Provider:  "openai",
		Model:     "saved-model",
		APIBase:   server.URL + "/v1",
		APIKeys:   config.SimpleSecureStrings("wrong-key"),
		CustomHeaders: map[string]string{
			"Authorization": "Bearer header-secret",
		},
	}}
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}

	h := NewHandler(configPath)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/models/0/test", nil))

	var response struct {
		Success bool   `json:"success"`
		Status  string `json:"status"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if rec.Code != http.StatusOK || response.Success || response.Status != modelStatusUnreachable {
		t.Fatalf("status=%d response=%+v, want failed probe", rec.Code, response)
	}
	if response.Error == "" {
		t.Fatal("failed probe should include an error detail")
	}
	if strings.Contains(response.Error, "wrong-key") || strings.Contains(response.Error, "header-secret") {
		t.Fatalf("probe error leaked credentials: %q", response.Error)
	}
}

func TestHandleTestInlineModelUsesStoredConnectionSettingsWithoutExposingKey(t *testing.T) {
	configPath, cleanup := setupModelTestEnv(t)
	defer cleanup()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer stored-key" || r.Header.Get("X-Audit") != "enabled" {
			http.Error(w, "missing stored connection settings", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"stored-model"}]}`))
	}))
	defer server.Close()

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	cfg.ModelList = []*config.ModelConfig{{
		ModelName:     "stored",
		Provider:      "openai",
		Model:         "stored-model",
		APIBase:       server.URL + "/v1",
		APIKeys:       config.SimpleSecureStrings("stored-key"),
		CustomHeaders: map[string]string{"X-Audit": "enabled"},
	}}
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}

	body := bytes.NewBufferString(`{"provider":"openai","model":"stored-model","api_base":"` + server.URL + `/v1","model_index":0}`)
	req := httptest.NewRequest(http.MethodPost, "/api/models/test-inline", body)
	req.Header.Set("Content-Type", "application/json")

	h := NewHandler(configPath)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	var response struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if !response.Success {
		t.Fatalf("inline probe failed: %s", rec.Body.String())
	}
}
