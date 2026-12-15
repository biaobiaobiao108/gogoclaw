package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/approval"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func botTestConfig(t *testing.T) (string, *config.Config) {
	t.Helper()
	workspace := t.TempDir()
	configPath := filepath.Join(workspace, "config.json")
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = workspace
	cfg.Agents.Defaults.ModelName = "default"
	model := &config.ModelConfig{
		ModelName: "default",
		Provider:  "openai",
		Model:     "gpt-4o",
	}
	model.SetEnabled(true)
	model.SetAPIKey("test-key")
	cfg.ModelList = []*config.ModelConfig{model}
	return configPath, cfg
}

func TestBotCreateEditAndCapabilityInheritance(t *testing.T) {
	configPath, cfg := botTestConfig(t)
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(configPath)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	create := performJSONRequest(t, mux, http.MethodPost, "/api/bots", map[string]any{
		"id": "researcher", "name": "Researcher", "avatar": "orbit", "tools": nil,
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", create.Code, create.Body.String())
	}
	loaded, err := config.LoadConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Agents.List) != 2 || loaded.Agents.List[0].ID != "main" || !loaded.Agents.List[0].Default {
		t.Fatalf("materialized agents = %#v", loaded.Agents.List)
	}
	researcher := loaded.Agents.List[1]
	if researcher.Tools != nil || researcher.Skills != nil || researcher.Model != nil {
		t.Fatalf("inherited capabilities = %#v", researcher)
	}

	update := performJSONRequest(t, mux, http.MethodPatch, "/api/bots/researcher", map[string]any{
		"avatar": "moon", "model": nil, "tools": []string{}, "skills": []string{},
	})
	if update.Code != http.StatusOK {
		t.Fatalf("update = %d %s", update.Code, update.Body.String())
	}
	loaded, err = config.LoadConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	researcher = loaded.Agents.List[1]
	if researcher.Avatar != "moon" || researcher.Model != nil || researcher.Tools == nil || len(researcher.Tools) != 0 || researcher.Skills == nil || len(researcher.Skills) != 0 {
		t.Fatalf("explicit capabilities = %#v", researcher)
	}

	changeID := performJSONRequest(t, mux, http.MethodPatch, "/api/bots/researcher", map[string]any{
		"id": "renamed", "name": "Researcher",
	})
	if changeID.Code != http.StatusBadRequest {
		t.Fatalf("id change = %d %s", changeID.Code, changeID.Body.String())
	}
	badAvatar := performJSONRequest(t, mux, http.MethodPost, "/api/bots", map[string]any{
		"id": "writer", "name": "Writer", "avatar": "unknown",
	})
	if badAvatar.Code != http.StatusBadRequest {
		t.Fatalf("bad avatar = %d %s", badAvatar.Code, badAvatar.Body.String())
	}
}

func TestBotArchiveConstraintsAndRestore(t *testing.T) {
	configPath, cfg := botTestConfig(t)
	cfg.Agents.MainBot = "main"
	cfg.Agents.List = []config.AgentConfig{
		{ID: "main", Default: true, Name: "Main Bot"},
		{ID: "support", Name: "Support"},
		{ID: "analyst", Name: "Analyst"},
	}
	cfg.Channels = config.ChannelsConfig{
		"telegram": {Enabled: false, Type: "telegram", InternalBots: config.FlexibleStringSlice{"support"}},
	}
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(configPath)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	if rec := performJSONRequest(t, mux, http.MethodPost, "/api/bots/main/archive", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("archive main = %d %s", rec.Code, rec.Body.String())
	}
	if rec := performJSONRequest(t, mux, http.MethodPost, "/api/bots/support/archive", nil); rec.Code != http.StatusConflict {
		t.Fatalf("archive channel bot = %d %s", rec.Code, rec.Body.String())
	}

	// Remove the channel reference, then add unresolved work and a pending approval.
	cfg.Channels["telegram"].InternalBots = nil
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cfg.Agents.Defaults.Workspace, "sessions")
	store, err := memory.NewSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	scope := json.RawMessage(`{"version":1,"agent_id":"analyst","channel":"pico","values":{"chat":"pico:analyst-session"}}`)
	if err := store.UpsertSessionMeta(ctx, "analyst-session", scope, nil); err != nil {
		t.Fatal(err)
	}
	turn, _ := json.Marshal(session.TurnCheckpoint{
		TurnID: "turn-analyst", Status: "awaiting_approval", UpdatedAt: time.Now(),
		Approval: &approval.Request{ID: "approval-analyst", Tool: "shell", Status: approval.StatusPending},
	})
	if err := store.SetTurn(ctx, "analyst-session", turn); err != nil {
		t.Fatal(err)
	}
	delegationStore, err := delegation.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer delegationStore.Close()
	service := delegation.New(delegationStore)
	task, err := service.Create(ctx, delegation.CreateRequest{
		Controller: "analyst-session", OriginChannel: "telegram", Bot: "support", Instruction: "review",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Action(ctx, task.ID, "pause", task.Version); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"analyst", "support"} {
		if rec := performJSONRequest(t, mux, http.MethodPost, "/api/bots/"+id+"/archive", nil); rec.Code != http.StatusConflict {
			t.Fatalf("archive %s with pending work = %d %s", id, rec.Code, rec.Body.String())
		}
	}

	// Archive a clean bot, hide it from the active roster, then restore it.
	if rec := performJSONRequest(t, mux, http.MethodPost, "/api/bots/support/archive", map[string]any{}); rec.Code != http.StatusConflict {
		t.Fatalf("archive support still paused = %d %s", rec.Code, rec.Body.String())
	}
	cleanConfig := *cfg
	cleanConfig.Agents.List = []config.AgentConfig{
		{ID: "main", Default: true, Name: "Main Bot"},
		{ID: "clean", Name: "Clean"},
	}
	if err := config.SaveConfig(configPath, &cleanConfig); err != nil {
		t.Fatal(err)
	}
	if rec := performJSONRequest(t, mux, http.MethodPost, "/api/bots/clean/archive", nil); rec.Code != http.StatusOK {
		t.Fatalf("archive clean = %d %s", rec.Code, rec.Body.String())
	}
	if rec := performJSONRequest(t, mux, http.MethodPatch, "/api/bots/clean", map[string]any{
		"name": "Renamed",
	}); rec.Code != http.StatusConflict {
		t.Fatalf("update archived = %d %s", rec.Code, rec.Body.String())
	}

	var active struct {
		Items []botSummary `json:"items"`
	}
	rec := performJSONRequest(t, mux, http.MethodGet, "/api/bots", nil)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &active) != nil {
		t.Fatalf("list active = %d %s", rec.Code, rec.Body.String())
	}
	for _, item := range active.Items {
		if item.ID == "clean" {
			t.Fatalf("archived bot remained active: %#v", active.Items)
		}
	}
	rec = performJSONRequest(t, mux, http.MethodGet, "/api/bots?archived=1", nil)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &active) != nil || len(active.Items) != 1 || active.Items[0].ID != "clean" || !active.Items[0].Archived {
		t.Fatalf("list archived = %d %s", rec.Code, rec.Body.String())
	}
	if rec := performJSONRequest(t, mux, http.MethodPost, "/api/bots/clean/restore", nil); rec.Code != http.StatusOK {
		t.Fatalf("restore = %d %s", rec.Code, rec.Body.String())
	}
}

func TestBotStatusPriority(t *testing.T) {
	cases := []struct {
		name      string
		activity  botActivity
		available bool
		want      string
	}{
		{"waiting over failed and running", botActivity{working: 2, failed: 1, waiting: 1}, true, "waiting"},
		{"failed over running", botActivity{working: 2, failed: 1}, true, "failed"},
		{"running", botActivity{working: 1}, false, "running"},
		{"unavailable", botActivity{}, false, "unavailable"},
		{"idle", botActivity{}, true, "idle"},
	}
	for _, tc := range cases {
		if got := deriveBotStatus(&tc.activity, tc.available); got != tc.want {
			t.Errorf("%s: status = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestInboxAndSessionFiltersAttributeBots(t *testing.T) {
	configPath, cfg := botTestConfig(t)
	cfg.Agents.MainBot = "alpha"
	cfg.Agents.List = []config.AgentConfig{
		{ID: "alpha", Default: true, Name: "Alpha"},
		{ID: "support", Name: "Support"},
		{ID: "main", Name: "Internal Main"},
	}
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cfg.Agents.Defaults.Workspace, "sessions")
	store, err := memory.NewSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	upsert := func(key, scopeJSON, content string) {
		t.Helper()
		if err := store.UpsertSessionMeta(ctx, key, json.RawMessage(scopeJSON), nil); err != nil {
			t.Fatal(err)
		}
		if err := store.AddFullMessage(ctx, key, providers.Message{Role: "user", Content: content}); err != nil {
			t.Fatal(err)
		}
	}
	upsert("alpha-session", `{"version":1,"agent_id":"alpha","channel":"pico","values":{"chat":"pico:alpha-chat"}}`, "hello alpha")
	upsert("support-session", `{"version":1,"agent_id":"support","channel":"pico","values":{"chat":"pico:support-chat"}}`, "hello support")
	upsert("internal-main-session", `{"version":1,"agent_id":"main","channel":"pico","values":{"chat":"pico:internal-main-chat"}}`, "hello internal main")
	upsert("legacy-unbound", `{"version":1,"channel":"pico","values":{"chat":"pico:legacy-unbound-chat"}}`, "hello legacy unbound")
	upsert("main-channel", `{"version":1,"agent_id":"alpha","channel":"telegram","values":{"chat":"direct:main-chat"}}`, "hello channel")
	turn, _ := json.Marshal(session.TurnCheckpoint{
		TurnID: "turn-support", Status: "awaiting_approval", UpdatedAt: time.Now(),
		Approval: &approval.Request{ID: "approval-support", Tool: "shell", Status: approval.StatusPending},
	})
	if err := store.SetTurn(ctx, "support-session", turn); err != nil {
		t.Fatal(err)
	}
	delegationStore, err := delegation.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer delegationStore.Close()
	service := delegation.New(delegationStore)
	task, err := service.Create(ctx, delegation.CreateRequest{Controller: "support-session", OriginChannel: "telegram", Bot: "support", Instruction: "wait"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Action(ctx, task.ID, "pause", task.Version); err != nil {
		t.Fatal(err)
	}

	handler := NewHandler(configPath)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	rec := performJSONRequest(t, mux, http.MethodGet, "/api/inbox", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("inbox = %d %s", rec.Code, rec.Body.String())
	}
	var inbox struct {
		Items []inboxItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &inbox); err != nil {
		t.Fatal(err)
	}
	var approvalItem, workItem *inboxItem
	for i := range inbox.Items {
		switch inbox.Items[i].Kind {
		case "approval":
			approvalItem = &inbox.Items[i]
		case "work":
			workItem = &inbox.Items[i]
		}
	}
	if approvalItem == nil || approvalItem.BotID != "support" {
		t.Fatalf("approval attribution = %#v", approvalItem)
	}
	if workItem == nil || workItem.BotID != "support" {
		t.Fatalf("work attribution = %#v", workItem)
	}

	var alphaPage sessionListResponse
	rec = performJSONRequest(t, mux, http.MethodGet, "/api/sessions?limit=30&bot_id=alpha", nil)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &alphaPage) != nil {
		t.Fatalf("alpha sessions = %d %s", rec.Code, rec.Body.String())
	}
	alphaIDs := map[string]bool{}
	for _, item := range alphaPage.Items {
		alphaIDs[item.ID] = true
		if item.BotID != "alpha" {
			t.Fatalf("alpha page item = %#v", item)
		}
	}
	if !alphaIDs["alpha-chat"] || !alphaIDs["legacy-unbound-chat"] || alphaIDs["support-chat"] || alphaIDs["internal-main-chat"] {
		t.Fatalf("alpha page IDs = %#v", alphaIDs)
	}

	var mainPage sessionListResponse
	rec = performJSONRequest(t, mux, http.MethodGet, "/api/sessions?limit=30&bot_id=main", nil)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &mainPage) != nil {
		t.Fatalf("main sessions = %d %s", rec.Code, rec.Body.String())
	}
	if len(mainPage.Items) != 1 || mainPage.Items[0].ID != "internal-main-chat" || mainPage.Items[0].BotID != "main" {
		t.Fatalf("main page = %#v", mainPage.Items)
	}

	rec = performJSONRequest(t, mux, http.MethodGet, "/api/sessions/search?q=hello&bot_id=alpha", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("search = %d %s", rec.Code, rec.Body.String())
	}
	var search []sessionSearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &search); err != nil {
		t.Fatal(err)
	}
	foundLegacy := false
	for _, item := range search {
		if item.BotID != "alpha" || strings.EqualFold(item.ID, "support-chat") || strings.EqualFold(item.ID, "internal-main-chat") {
			t.Fatalf("search result = %#v", search)
		}
		if item.ID == "legacy-unbound-chat" {
			foundLegacy = true
		}
	}
	if !foundLegacy {
		t.Fatalf("legacy unbound search results = %#v", search)
	}
}
