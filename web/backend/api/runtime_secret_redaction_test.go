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

func TestRedactedConfigForResponseLeavesSourceUnchanged(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.ModelList = []*config.ModelConfig{{
		ModelName:     "model",
		Model:         "openai/test",
		CustomHeaders: map[string]string{"Authorization": "Bearer model-secret", "X-Trace": "visible-source"},
		ExtraBody: map[string]any{
			"api_key":     "extra-secret",
			"accessToken": "camel-secret",
			"nested": []any{map[string]any{
				"refreshToken": "nested-secret",
				"temperature":  0.4,
			}},
			"temperature": 0.2,
		},
	}}
	cfg.Hooks.Processes = map[string]config.ProcessHookConfig{
		"observer": {Env: map[string]string{"API_TOKEN": "hook-secret", "MODE": "strict"}},
	}
	cfg.Tools.MCP.Servers = map[string]config.MCPServerConfig{
		"docs": {
			Env:     map[string]string{"DATABASE_URL": "postgres://user:pass@example/db"},
			Headers: map[string]string{"Authorization": "Bearer mcp-secret"},
		},
	}

	redacted := redactedConfigForResponse(cfg)
	model := redacted.ModelList[0]
	if model.CustomHeaders["Authorization"] != redactedRuntimeSecret ||
		model.CustomHeaders["X-Trace"] != redactedRuntimeSecret {
		t.Fatalf("custom headers = %#v, want redacted values", model.CustomHeaders)
	}
	if model.ExtraBody["api_key"] != redactedRuntimeSecret ||
		model.ExtraBody["accessToken"] != redactedRuntimeSecret ||
		model.ExtraBody["temperature"] != 0.2 {
		t.Fatalf("extra body = %#v, want only sensitive values redacted", model.ExtraBody)
	}
	nested := model.ExtraBody["nested"].([]any)[0].(map[string]any)
	if nested["refreshToken"] != redactedRuntimeSecret || nested["temperature"] != 0.4 {
		t.Fatalf("nested extra body = %#v, want nested sensitive value redacted", nested)
	}
	if redacted.Hooks.Processes["observer"].Env["API_TOKEN"] != redactedRuntimeSecret ||
		redacted.Hooks.Processes["observer"].Env["MODE"] != redactedRuntimeSecret {
		t.Fatalf("hook env = %#v, want redacted values", redacted.Hooks.Processes["observer"].Env)
	}
	server := redacted.Tools.MCP.Servers["docs"]
	if server.Env["DATABASE_URL"] != redactedRuntimeSecret ||
		server.Headers["Authorization"] != redactedRuntimeSecret {
		t.Fatalf("MCP server = %#v, want redacted env and headers", server)
	}

	if cfg.ModelList[0].CustomHeaders["Authorization"] != "Bearer model-secret" ||
		cfg.Hooks.Processes["observer"].Env["API_TOKEN"] != "hook-secret" {
		t.Fatal("redaction mutated the source config")
	}
}

func TestRestoreRedactedAnyMapRestoresNestedArrays(t *testing.T) {
	restored := restoreRedactedAnyMap(
		map[string]any{
			"nested": []any{map[string]any{
				"refreshToken": redactedRuntimeSecret,
				"temperature":  0.5,
			}},
		},
		map[string]any{
			"nested": []any{map[string]any{
				"refreshToken": "nested-secret",
				"temperature":  0.4,
			}},
		},
	)
	nested := restored["nested"].([]any)[0].(map[string]any)
	if nested["refreshToken"] != "nested-secret" || nested["temperature"] != 0.5 {
		t.Fatalf("restored extra body = %#v", restored)
	}
}

func TestIsSensitiveRuntimeKey(t *testing.T) {
	for _, key := range []string{
		"accessToken", "refresh_token", "clientSecret", "apiKey",
		"private-key", "Authorization", "proxyAuthorization", "X-API-Key",
	} {
		if !isSensitiveRuntimeKey(key) {
			t.Errorf("isSensitiveRuntimeKey(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"temperature", "max_tokens", "reasoning_effort"} {
		if isSensitiveRuntimeKey(key) {
			t.Errorf("isSensitiveRuntimeKey(%q) = true, want false", key)
		}
	}
}

func TestRuntimeSecretRoutesRedactAndRestoreValues(t *testing.T) {
	configPath, cleanup := setupModelTestEnv(t)
	defer cleanup()

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	cfg.ModelList = []*config.ModelConfig{{
		ModelName: "secure",
		Provider:  "openai",
		Model:     "secure-model",
		CustomHeaders: map[string]string{
			"Authorization": "Bearer model-secret",
			"X-Trace":       "trace-secret",
		},
		ExtraBody: map[string]any{"api_key": "extra-secret", "temperature": 0.2},
	}}
	cfg.Hooks.Processes = map[string]config.ProcessHookConfig{
		"observer": {Env: map[string]string{"API_TOKEN": "hook-secret", "MODE": "strict"}},
	}
	cfg.Tools.MCP.Servers = map[string]config.MCPServerConfig{
		"docs": {Headers: map[string]string{"Authorization": "Bearer mcp-secret"}},
	}
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}

	h := NewHandler(configPath)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	configRec := httptest.NewRecorder()
	mux.ServeHTTP(configRec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	configBody := configRec.Body.String()
	for _, secret := range []string{"model-secret", "trace-secret", "extra-secret", "hook-secret", "mcp-secret"} {
		if strings.Contains(configBody, secret) {
			t.Fatalf("GET /api/config leaked %q", secret)
		}
	}
	if !strings.Contains(configBody, redactedRuntimeSecret) {
		t.Fatal("GET /api/config did not return a redaction placeholder")
	}

	modelsRec := httptest.NewRecorder()
	mux.ServeHTTP(modelsRec, httptest.NewRequest(http.MethodGet, "/api/models", nil))
	modelsBody := modelsRec.Body.String()
	for _, secret := range []string{"model-secret", "trace-secret", "extra-secret"} {
		if strings.Contains(modelsBody, secret) {
			t.Fatalf("GET /api/models leaked %q", secret)
		}
	}

	patch := bytes.NewBufferString(`{
		"hooks":{"processes":{"observer":{"env":{"API_TOKEN":"[NOT_HERE]","MODE":"new-mode"}}}},
		"tools":{"mcp":{"servers":{"docs":{"headers":{"Authorization":"[NOT_HERE]"}}}}},
		"model_list":[{
			"model_name":"secure",
			"provider":"openai",
			"model":"secure-model",
			"custom_headers":{"Authorization":"[NOT_HERE]","X-Trace":"[NOT_HERE]","X-New":"new-value"},
			"extra_body":{"api_key":"[NOT_HERE]","temperature":0.3}
		}]
	}`)
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/config", patch)
	patchReq.Header.Set("Content-Type", "application/json")
	patchRec := httptest.NewRecorder()
	mux.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/config status = %d, body=%s", patchRec.Code, patchRec.Body.String())
	}

	after, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if after.Hooks.Processes["observer"].Env["API_TOKEN"] != "hook-secret" ||
		after.Hooks.Processes["observer"].Env["MODE"] != "new-mode" {
		t.Fatalf("hook env after patch = %#v", after.Hooks.Processes["observer"].Env)
	}
	if after.Tools.MCP.Servers["docs"].Headers["Authorization"] != "Bearer mcp-secret" {
		t.Fatalf("MCP headers after patch = %#v", after.Tools.MCP.Servers["docs"].Headers)
	}
	model := after.ModelList[0]
	if model.CustomHeaders["Authorization"] != "Bearer model-secret" ||
		model.CustomHeaders["X-Trace"] != "trace-secret" ||
		model.CustomHeaders["X-New"] != "new-value" {
		t.Fatalf("model headers after patch = %#v", model.CustomHeaders)
	}
	if model.ExtraBody["api_key"] != "extra-secret" || model.ExtraBody["temperature"] != 0.3 {
		t.Fatalf("model extra body after patch = %#v", model.ExtraBody)
	}

	roundTripRec := httptest.NewRecorder()
	mux.ServeHTTP(roundTripRec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	var roundTrip map[string]any
	if err := json.Unmarshal(roundTripRec.Body.Bytes(), &roundTrip); err != nil {
		t.Fatalf("Unmarshal() GET config error = %v", err)
	}
	hooks := roundTrip["hooks"].(map[string]any)
	processes := hooks["processes"].(map[string]any)
	observer := processes["observer"].(map[string]any)
	env := observer["env"].(map[string]any)
	env["MODE"] = "put-mode"
	putBody, err := json.Marshal(roundTrip)
	if err != nil {
		t.Fatalf("Marshal() PUT config error = %v", err)
	}
	putReq := httptest.NewRequest(http.MethodPut, "/api/config", bytes.NewReader(putBody))
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()
	mux.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT /api/config status = %d, body=%s", putRec.Code, putRec.Body.String())
	}
	afterPut, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig() after PUT error = %v", err)
	}
	if afterPut.Hooks.Processes["observer"].Env["API_TOKEN"] != "hook-secret" ||
		afterPut.Hooks.Processes["observer"].Env["MODE"] != "put-mode" {
		t.Fatalf("hook env after PUT = %#v", afterPut.Hooks.Processes["observer"].Env)
	}
	if afterPut.Tools.MCP.Servers["docs"].Headers["Authorization"] != "Bearer mcp-secret" {
		t.Fatalf("MCP headers after PUT = %#v", afterPut.Tools.MCP.Servers["docs"].Headers)
	}
	putModel := afterPut.ModelList[0]
	if putModel.CustomHeaders["Authorization"] != "Bearer model-secret" ||
		putModel.CustomHeaders["X-New"] != "new-value" ||
		putModel.ExtraBody["api_key"] != "extra-secret" {
		t.Fatalf("model secrets after PUT: headers=%#v extra=%#v", putModel.CustomHeaders, putModel.ExtraBody)
	}
}
