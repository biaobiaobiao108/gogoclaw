package model

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
)

func TestFetchOpenAIModels_DataEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/models", r.URL.Path)
		assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-foo","name":"Foo"},{"id":"gpt-bar"}]}`))
	}))
	defer srv.Close()

	entries, err := fetchOpenAIModels(srv.URL, "secret")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "gpt-foo", entries[0].ID)
	assert.Equal(t, "Foo", entries[0].Name)
	assert.Equal(t, "gpt-bar", entries[1].ID)
}

func TestFetchOpenAIModels_BareArray(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"a"},{"id":"b"}]`))
	}))
	defer srv.Close()

	entries, err := fetchOpenAIModels(srv.URL, "secret")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "a", entries[0].ID)
	assert.Equal(t, "b", entries[1].ID)
}

func TestFetchOpenAIModels_TrimsTrailingSlash(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"data":[{"id":"x"}]}`))
	}))
	defer srv.Close()

	_, err := fetchOpenAIModels(srv.URL+"/", "k")
	require.NoError(t, err)
	assert.Equal(t, "/models", gotPath)
}

func TestFetchOpenAIModels_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()

	_, err := fetchOpenAIModels(srv.URL, "bad")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 401")
}

func TestFetchOpenAIModels_HTTPErrorReadFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body := "short"
		w.Header().Set("Content-Length", strconv.Itoa(len(body)+1))
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	_, err := fetchOpenAIModels(srv.URL, "bad")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read error response")
	assert.Contains(t, err.Error(), "unexpected EOF")
}

func TestFetchOpenAIModels_EmptyDataEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()

	entries, err := fetchOpenAIModels(srv.URL, "k")
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestFetchOpenAIModels_EmptyBareArray(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	entries, err := fetchOpenAIModels(srv.URL, "k")
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestFetchOpenAIModels_UnrecognizedShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"models":"not-supported"}`))
	}))
	defer srv.Close()

	_, err := fetchOpenAIModels(srv.URL, "k")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unrecognized shape")
}

func TestFetchOpenAIModels_RequiresInputs(t *testing.T) {
	_, err := fetchOpenAIModels("", "k")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "api base")

	_, err = fetchOpenAIModels("https://example.com", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "api key")
}

func TestRunAdd_WithExplicitModel_NoNetwork(t *testing.T) {
	initTest(t)

	out := &bytes.Buffer{}
	err := runAdd(addOptions{
		apiBase:   "https://invalid.invalid/v1",
		apiKey:    "k",
		modelID:   "explicit-model",
		alias:     "myalias",
		modelType: "openai-compatible",
		stdout:    out,
	})
	require.NoError(t, err)
	assert.Contains(t, out.String(), "Saved model 'myalias' (explicit-model)")

	cfg, err := config.LoadConfig(configPath)
	require.NoError(t, err)
	assert.Equal(t, "myalias", cfg.Agents.Defaults.GetModelName())
	added := findModelByName(cfg, "myalias")
	require.NotNil(t, added, "expected model 'myalias' in model_list")
	assert.Equal(t, "explicit-model", added.Model)
	assert.Equal(t, "https://invalid.invalid/v1", added.APIBase)
	assert.True(t, added.Enabled)
	require.Len(t, added.APIKeys, 1)
	assert.Equal(t, "k", added.APIKeys[0].String())
}

func findModelByName(cfg *config.Config, name string) *config.ModelConfig {
	for _, m := range cfg.ModelList {
		if m != nil && m.ModelName == name {
			return m
		}
	}
	return nil
}

func TestRunAdd_FetchListsModelsWhenModelMissing(t *testing.T) {
	initTest(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer my-key", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"data":[{"id":"m1"},{"id":"m2"}]}`))
	}))
	defer srv.Close()

	out := &bytes.Buffer{}
	err := runAdd(addOptions{
		apiBase:   srv.URL,
		apiKey:    "my-key",
		alias:     defaultAliasName,
		modelType: "openai-compatible",
		stdout:    out,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--model")
	assert.Contains(t, out.String(), "m1")
	assert.Contains(t, out.String(), "m2")
}

func TestRunAdd_UpsertsExistingAlias(t *testing.T) {
	initTest(t)

	first := &bytes.Buffer{}
	require.NoError(t, runAdd(addOptions{
		apiBase: "https://a.example/v1",
		apiKey:  "k1",
		modelID: "m1",
		alias:   "shared",
		stdout:  first,
	}))

	second := &bytes.Buffer{}
	require.NoError(t, runAdd(addOptions{
		apiBase: "https://b.example/v1",
		apiKey:  "k2",
		modelID: "m2",
		alias:   "shared",
		stdout:  second,
	}))

	cfg, err := config.LoadConfig(configPath)
	require.NoError(t, err)
	matches := 0
	for _, m := range cfg.ModelList {
		if m != nil && m.ModelName == "shared" {
			matches++
		}
	}
	assert.Equal(t, 1, matches, "alias should be updated, not duplicated")

	updated := findModelByName(cfg, "shared")
	require.NotNil(t, updated)
	assert.Equal(t, "m2", updated.Model)
	assert.Equal(t, "https://b.example/v1", updated.APIBase)
	assert.Equal(t, "k2", updated.APIKeys[0].String())
}

func TestRunAdd_RejectsUnsupportedType(t *testing.T) {
	initTest(t)

	err := runAdd(addOptions{
		apiBase:   "https://x/v1",
		apiKey:    "k",
		modelID:   "m",
		alias:     "a",
		modelType: "anthropic",
		stdout:    &bytes.Buffer{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported --type")
}
