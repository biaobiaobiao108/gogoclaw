package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

func TestProbeLocalModelAvailability_OpenAICompatibleIncludesAPIKey(t *testing.T) {
	const apiKey = "test-api-key"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("path = %q, want %q", r.URL.Path, "/v1/models")
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+apiKey {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"custom-model"}]}`))
	}))
	defer srv.Close()

	model := &config.ModelConfig{
		Model:   "openai/custom-model",
		APIBase: srv.URL + "/v1",
	}
	model.SetAPIKey(apiKey)

	if !probeLocalModelAvailability(model) {
		t.Fatal("probeLocalModelAvailability() = false, want true when api_key is configured")
	}
}

func TestProbeConfiguredModelNormalizesWildcardLocalAPIBase(t *testing.T) {
	resetModelProbeHooks(t)

	var gotBase string
	probeProviderModelFunc = func(_ context.Context, model *config.ModelConfig, _ *http.Client) error {
		gotBase = model.APIBase
		return nil
	}
	model := &config.ModelConfig{
		Model:   "vllm/custom-model",
		APIBase: "http://0.0.0.0:8000/v1",
	}
	if err := probeConfiguredModel(context.Background(), model, time.Second); err != nil {
		t.Fatalf("probeConfiguredModel() error = %v", err)
	}
	if gotBase != "http://127.0.0.1:8000/v1" {
		t.Fatalf("probe API base = %q, want normalized loopback base", gotBase)
	}
}

func TestProbeOpenAICompatibleModel_SupportsBareArrayModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("path = %q, want %q", r.URL.Path, "/v1/models")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[{"id":"gpt-4o-mini"},{"id":"deepseek-r1"}]`)
	}))
	defer srv.Close()

	model := &config.ModelConfig{Model: "openai/gpt-4o-mini", APIBase: srv.URL + "/v1"}
	if err := probeConfiguredModel(context.Background(), model, time.Second); err != nil {
		t.Fatalf("probeConfiguredModel() error = %v, want nil for bare array /models response", err)
	}
}

func TestRequiresRuntimeProbe_LMStudio(t *testing.T) {
	if !requiresRuntimeProbe(&config.ModelConfig{
		Model: "lmstudio/openai/gpt-oss-20b",
	}) {
		t.Fatal("requiresRuntimeProbe(lmstudio with default base) = false, want true")
	}

	if requiresRuntimeProbe(&config.ModelConfig{
		Model:   "lmstudio/openai/gpt-oss-20b",
		APIBase: "https://api.example.com/v1",
	}) {
		t.Fatal("requiresRuntimeProbe(lmstudio with remote base) = true, want false")
	}
}

func TestRequiresRuntimeProbe_GPT4Free(t *testing.T) {
	if !requiresRuntimeProbe(&config.ModelConfig{
		Model: "gpt4free/gpt-4o-mini",
	}) {
		t.Fatal("requiresRuntimeProbe(gpt4free with default base) = false, want true")
	}

	if requiresRuntimeProbe(&config.ModelConfig{
		Model:   "gpt4free/gpt-4o-mini",
		APIBase: "https://g4f.space/v1",
	}) {
		t.Fatal("requiresRuntimeProbe(gpt4free with remote base) = true, want false")
	}
}

func TestHasModelConfiguration_AzureAllowsEntraIdentityWithoutAPIKey(t *testing.T) {
	model := &config.ModelConfig{
		Provider: "azure",
		Model:    "gpt-4o",
		APIBase:  "https://example.openai.azure.com",
	}
	if !hasModelConfiguration(model) {
		t.Fatal("Azure configuration with api_base should allow Entra ID authentication")
	}

	model.APIBase = ""
	if hasModelConfiguration(model) {
		t.Fatal("Azure configuration without api_base should stay unconfigured")
	}
}

func TestModelProbeAPIBase_LMStudioDefault(t *testing.T) {
	got := modelProbeAPIBase(&config.ModelConfig{Model: "lmstudio/openai/gpt-oss-20b"})
	if got != "http://localhost:1234/v1" {
		t.Fatalf("modelProbeAPIBase(lmstudio) = %q, want %q", got, "http://localhost:1234/v1")
	}
}

func TestModelProbeAPIBase_GPT4FreeDefault(t *testing.T) {
	got := modelProbeAPIBase(&config.ModelConfig{Model: "gpt4free/gpt-4o-mini"})
	if got != "http://localhost:1337/v1" {
		t.Fatalf("modelProbeAPIBase(gpt4free) = %q, want %q", got, "http://localhost:1337/v1")
	}
}

func TestProbeLocalModelAvailability_LMStudioUsesOpenAICompatibleProbe(t *testing.T) {
	resetModelProbeHooks(t)

	called := false
	probeProviderModelFunc = func(_ context.Context, modelConfig *config.ModelConfig, _ *http.Client) error {
		called = true
		apiBase := modelProbeAPIBase(modelConfig)
		_, modelID := splitModel(modelConfig)
		if apiBase != "http://localhost:1234/v1" {
			t.Fatalf("apiBase = %q, want %q", apiBase, "http://localhost:1234/v1")
		}
		if modelID != "openai/gpt-oss-20b" {
			t.Fatalf("modelID = %q, want %q", modelID, "openai/gpt-oss-20b")
		}
		if modelConfig.APIKey() != "" {
			t.Fatalf("apiKey = %q, want empty", modelConfig.APIKey())
		}
		return nil
	}

	model := &config.ModelConfig{Model: "lmstudio/openai/gpt-oss-20b"}
	if !probeLocalModelAvailability(model) {
		t.Fatal("probeLocalModelAvailability(lmstudio) = false, want true")
	}
	if !called {
		t.Fatal("provider probe was not called for lmstudio")
	}
}

func TestProbeLocalModelAvailability_GPT4FreeUsesOpenAICompatibleProbe(t *testing.T) {
	resetModelProbeHooks(t)

	called := false
	probeProviderModelFunc = func(_ context.Context, modelConfig *config.ModelConfig, _ *http.Client) error {
		called = true
		apiBase := modelProbeAPIBase(modelConfig)
		_, modelID := splitModel(modelConfig)
		if apiBase != "http://localhost:1337/v1" {
			t.Fatalf("apiBase = %q, want %q", apiBase, "http://localhost:1337/v1")
		}
		if modelID != "gpt-4o-mini" {
			t.Fatalf("modelID = %q, want %q", modelID, "gpt-4o-mini")
		}
		if modelConfig.APIKey() != "" {
			t.Fatalf("apiKey = %q, want empty", modelConfig.APIKey())
		}
		return nil
	}

	model := &config.ModelConfig{Model: "gpt4free/gpt-4o-mini"}
	if !probeLocalModelAvailability(model) {
		t.Fatal("probeLocalModelAvailability(gpt4free) = false, want true")
	}
	if !called {
		t.Fatal("provider probe was not called for gpt4free")
	}
}

func TestModelProbeCacheKey_DifferentAPIKeysProduceDifferentKeys(t *testing.T) {
	base := &config.ModelConfig{
		ModelName:   "local-vllm",
		Model:       "vllm/custom-model",
		APIBase:     "http://127.0.0.1:8000/v1",
		AuthMethod:  "local",
		ConnectMode: "",
	}

	m1 := *base
	m1.SetAPIKey("key-a")
	m2 := *base
	m2.SetAPIKey("key-b")

	k1 := modelProbeCacheKey(&m1)
	k2 := modelProbeCacheKey(&m2)
	if k1 == k2 {
		t.Fatal("modelProbeCacheKey() should differ when api key changes")
	}
}

func TestModelProbeCacheKey_NormalizesTrailingSlashInAPIBase(t *testing.T) {
	m1 := &config.ModelConfig{
		ModelName: "local-vllm",
		Model:     "vllm/custom-model",
		APIBase:   "http://127.0.0.1:8000/v1",
	}
	m2 := &config.ModelConfig{
		ModelName: "local-vllm",
		Model:     "vllm/custom-model",
		APIBase:   "http://127.0.0.1:8000/v1/",
	}

	k1 := modelProbeCacheKey(m1)
	k2 := modelProbeCacheKey(m2)
	if k1 != k2 {
		t.Fatalf("modelProbeCacheKey() mismatch for equivalent api_base values: %q vs %q", k1, k2)
	}
}

func TestModelProbeCacheKey_IgnoresDisplayAndConnectionFields(t *testing.T) {
	base := &config.ModelConfig{
		ModelName:   "vllm-one",
		Model:       "vllm/custom-model",
		APIBase:     "http://127.0.0.1:8000/v1",
		AuthMethod:  "none",
		ConnectMode: "http",
	}
	changed := &config.ModelConfig{
		ModelName:   "vllm-two",
		Model:       "vllm/custom-model",
		APIBase:     "http://127.0.0.1:8000/v1",
		AuthMethod:  "token",
		ConnectMode: "ws",
	}

	k1 := modelProbeCacheKey(base)
	k2 := modelProbeCacheKey(changed)
	if k1 != k2 {
		t.Fatalf("modelProbeCacheKey() should ignore non-probe fields, got %q vs %q", k1, k2)
	}
}

func TestProbeLocalModelAvailability_SuccessBackoff(t *testing.T) {
	resetModelProbeHooks(t)

	now := time.Unix(1700000000, 0)
	modelProbeNowFunc = func() time.Time { return now }

	calls := 0
	probeProviderModelFunc = func(_ context.Context, _ *config.ModelConfig, _ *http.Client) error {
		calls++
		return nil
	}

	model := &config.ModelConfig{
		ModelName: "local-vllm",
		Model:     "vllm/custom-model",
		APIBase:   "http://127.0.0.1:8000/v1",
	}

	if !probeLocalModelAvailability(model) {
		t.Fatal("first probe result = false, want true")
	}
	if calls != 1 {
		t.Fatalf("probe calls after first probe = %d, want 1", calls)
	}

	if !probeLocalModelAvailability(model) {
		t.Fatal("cached probe result = false, want true")
	}
	if calls != 1 {
		t.Fatalf("probe calls after immediate re-check = %d, want 1", calls)
	}

	now = now.Add(modelProbeSuccessBaseInterval)
	if !probeLocalModelAvailability(model) {
		t.Fatal("second probe result = false, want true")
	}
	if calls != 2 {
		t.Fatalf("probe calls after success backoff window = %d, want 2", calls)
	}

	now = now.Add(modelProbeSuccessBaseInterval)
	if !probeLocalModelAvailability(model) {
		t.Fatal("cached result after doubled backoff = false, want true")
	}
	if calls != 2 {
		t.Fatalf("probe calls before doubled backoff expires = %d, want 2", calls)
	}

	now = now.Add(modelProbeSuccessBaseInterval)
	if !probeLocalModelAvailability(model) {
		t.Fatal("third probe result = false, want true")
	}
	if calls != 3 {
		t.Fatalf("probe calls after doubled backoff expires = %d, want 3", calls)
	}
}

func TestProbeLocalModelAvailability_FailureBackoff(t *testing.T) {
	resetModelProbeHooks(t)

	now := time.Unix(1700000100, 0)
	modelProbeNowFunc = func() time.Time { return now }

	calls := 0
	probeProviderModelFunc = func(_ context.Context, _ *config.ModelConfig, _ *http.Client) error {
		calls++
		return fmt.Errorf("unreachable")
	}

	model := &config.ModelConfig{
		ModelName: "local-vllm",
		Model:     "vllm/custom-model",
		APIBase:   "http://127.0.0.1:8000/v1",
	}

	if probeLocalModelAvailability(model) {
		t.Fatal("first probe result = true, want false")
	}
	if calls != 1 {
		t.Fatalf("probe calls after first failure = %d, want 1", calls)
	}

	if probeLocalModelAvailability(model) {
		t.Fatal("cached failed probe result = true, want false")
	}
	if calls != 1 {
		t.Fatalf("probe calls after immediate failed re-check = %d, want 1", calls)
	}

	now = now.Add(modelProbeFailureBaseInterval)
	if probeLocalModelAvailability(model) {
		t.Fatal("second failed probe result = true, want false")
	}
	if calls != 2 {
		t.Fatalf("probe calls after failure backoff window = %d, want 2", calls)
	}

	now = now.Add(modelProbeFailureBaseInterval)
	if probeLocalModelAvailability(model) {
		t.Fatal("cached failure after doubled backoff = true, want false")
	}
	if calls != 2 {
		t.Fatalf("probe calls before doubled failure backoff expires = %d, want 2", calls)
	}

	now = now.Add(modelProbeFailureBaseInterval)
	if probeLocalModelAvailability(model) {
		t.Fatal("third failed probe result = true, want false")
	}
	if calls != 3 {
		t.Fatalf("probe calls after doubled failure backoff expires = %d, want 3", calls)
	}
}

func TestProbeLocalModelAvailability_ResultFlipResetsBackoff(t *testing.T) {
	resetModelProbeHooks(t)

	now := time.Unix(1700000200, 0)
	modelProbeNowFunc = func() time.Time { return now }

	results := []bool{true, false, false}
	index := 0
	probeProviderModelFunc = func(_ context.Context, _ *config.ModelConfig, _ *http.Client) error {
		if index >= len(results) {
			return fmt.Errorf("unexpected probe")
		}
		result := results[index]
		index++
		if result {
			return nil
		}
		return fmt.Errorf("unreachable")
	}

	model := &config.ModelConfig{
		ModelName: "local-vllm",
		Model:     "vllm/custom-model",
		APIBase:   "http://127.0.0.1:8000/v1",
	}

	if !probeLocalModelAvailability(model) {
		t.Fatal("first probe result = false, want true")
	}

	now = now.Add(modelProbeSuccessBaseInterval)
	if probeLocalModelAvailability(model) {
		t.Fatal("second probe result = true, want false")
	}

	now = now.Add(modelProbeFailureBaseInterval)
	if probeLocalModelAvailability(model) {
		t.Fatal("third probe result = true, want false")
	}

	if index != 3 {
		t.Fatalf("probe invocations = %d, want 3", index)
	}
}

func TestProbeLocalModelAvailability_DeduplicatesInflightProbe(t *testing.T) {
	resetModelProbeHooks(t)

	now := time.Unix(1700000300, 0)
	modelProbeNowFunc = func() time.Time { return now }

	var calls int32
	probeStarted := make(chan struct{})
	releaseProbe := make(chan struct{})

	probeProviderModelFunc = func(_ context.Context, _ *config.ModelConfig, _ *http.Client) error {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(probeStarted)
		}
		<-releaseProbe
		return nil
	}

	model := &config.ModelConfig{
		ModelName: "local-vllm",
		Model:     "vllm/custom-model",
		APIBase:   "http://127.0.0.1:8000/v1",
	}

	const workers = 8
	var wg sync.WaitGroup
	results := make(chan bool, workers)
	workerStarted := make(chan struct{}, workers)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			workerStarted <- struct{}{}
			results <- probeLocalModelAvailability(model)
		}()
	}

	for range workers {
		<-workerStarted
	}

	select {
	case <-probeStarted:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("probe did not start in time")
	}

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("concurrent probe calls = %d, want 1", got)
	}

	close(releaseProbe)
	wg.Wait()
	close(results)

	for result := range results {
		if !result {
			t.Fatal("deduplicated probe result = false, want true")
		}
	}

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("final probe calls = %d, want 1", got)
	}
}
