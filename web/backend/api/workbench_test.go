package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/approval"
	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func TestInboxReadStateDoesNotResolveWork(t *testing.T) {
	workspace := t.TempDir()
	configPath := filepath.Join(workspace, "config.json")
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = workspace
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(workspace, "sessions")
	store, err := memory.NewSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope := json.RawMessage(`{"version":1,"agent_id":"main","channel":"telegram","dimensions":["chat"],"values":{"chat":"direct:chat-1"}}`)
	if err := store.UpsertSessionMeta(ctx, "channel-session", scope, nil); err != nil {
		t.Fatal(err)
	}
	turn, _ := json.Marshal(session.TurnCheckpoint{
		TurnID: "turn-1", Status: "running", UpdatedAt: time.Now(),
		Approval: &approval.Request{ID: "approval-1", Tool: "shell", Status: approval.StatusPending, RiskSummary: "Runs a command"},
	})
	if err := store.SetTurn(ctx, "channel-session", turn); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()

	handler := NewHandler(configPath)
	items, err := handler.loadInboxItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var approvalItem, conversationItem *inboxItem
	for i := range items {
		switch items[i].Kind {
		case "approval":
			approvalItem = &items[i]
		case "conversation":
			conversationItem = &items[i]
		}
	}
	if approvalItem == nil || conversationItem == nil || len(items) != 2 {
		t.Fatalf("items = %#v", items)
	}
	conversationVersion := conversationItem.Version
	if conversationItem.SessionID != "channel-session" || conversationItem.SessionKey != "channel-session" {
		t.Fatalf("conversation item = %#v", conversationItem)
	}
	store, err = memory.OpenSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MarkInboxRead(ctx, approvalItem.ID, approvalItem.Version); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMessage(ctx, "channel-session", "user", "a later external message"); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	items, err = handler.loadInboxItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	approvalItem = nil
	conversationItem = nil
	for i := range items {
		switch items[i].Kind {
		case "approval":
			approvalItem = &items[i]
		case "conversation":
			conversationItem = &items[i]
		}
	}
	if approvalItem == nil || !approvalItem.Read {
		t.Fatalf("approval resolved after read: %#v", items)
	}
	if conversationItem == nil || conversationItem.Read || conversationItem.Version == conversationVersion {
		t.Fatalf("conversation read state did not follow the changed version: %#v", conversationItem)
	}
}

func TestChannelTaskWorkAppearsInInboxUntilCompleted(t *testing.T) {
	workspace := t.TempDir()
	configPath := filepath.Join(workspace, "config.json")
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = workspace
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(workspace, "sessions")
	store, err := delegation.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := delegation.New(store)
	task, err := service.Create(context.Background(), delegation.CreateRequest{
		Controller: "main-channel", OriginChannel: "telegram", Bot: "support",
		Instruction: "inspect this",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"pause"} {
		if _, err = service.Action(context.Background(), task.ID, action, task.Version); err != nil {
			t.Fatal(err)
		}
	}
	_ = store.Close()
	handler := NewHandler(configPath)
	items, err := handler.loadInboxItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Kind != "work" {
		t.Fatalf("items = %#v", items)
	}
}

func TestInboxExposesPicoSessionAndDistinctWorkActions(t *testing.T) {
	workspace := t.TempDir()
	configPath := filepath.Join(workspace, "config.json")
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = workspace
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(workspace, "sessions")
	store, err := memory.NewSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope := json.RawMessage(`{"version":1,"agent_id":"main","channel":"pico","dimensions":["chat"],"values":{"chat":"pico:web-session-1"}}`)
	if err := store.UpsertSessionMeta(ctx, "pico-key", scope, nil); err != nil {
		t.Fatal(err)
	}
	turn, _ := json.Marshal(session.TurnCheckpoint{
		TurnID: "turn-1", Status: "running", UpdatedAt: time.Now(),
		Approval: &approval.Request{ID: "approval-1", Tool: "shell", Status: approval.StatusPending, RiskSummary: "Runs a command"},
	})
	if err := store.SetTurn(ctx, "pico-key", turn); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()

	delegationStore, err := delegation.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := delegation.New(delegationStore)
	task, err := service.Create(ctx, delegation.CreateRequest{
		Controller: "pico-key", OriginChannel: "telegram", Bot: "support",
		Instruction: "waiting work",
	})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := delegationStore.Claim(ctx, "worker")
	if err != nil || claimed == nil {
		t.Fatalf("claim = %#v, %v", claimed, err)
	}
	if _, err := delegationStore.Finish(ctx, delegation.FinishRequest{ID: task.ID, State: delegation.StateWaitingUser, Error: "needs attention", Worker: "worker"}); err != nil {
		t.Fatal(err)
	}
	_ = delegationStore.Close()

	handler := NewHandler(configPath)
	items, err := handler.loadInboxItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var approvalItem, workItem *inboxItem
	for i := range items {
		switch items[i].Kind {
		case "approval":
			approvalItem = &items[i]
		case "work":
			workItem = &items[i]
		}
	}
	if approvalItem == nil || approvalItem.SessionID != "web-session-1" {
		t.Fatalf("approval item = %#v", approvalItem)
	}
	if workItem == nil || !strings.Contains(strings.Join(workItem.Actions, ","), "retry") ||
		!strings.Contains(strings.Join(workItem.Actions, ","), "cancel") {
		t.Fatalf("work item = %#v", workItem)
	}
	if err := handler.applyInboxWorkAction(ctx, *workItem, "retry"); err != nil {
		t.Fatal(err)
	}
	delegationStore, err = delegation.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer delegationStore.Close()
	retried, err := delegationStore.Get(ctx, task.ID)
	if err != nil || retried.State != delegation.StateQueued {
		t.Fatalf("retried task = %#v, %v", retried, err)
	}
}

func TestSessionBelongsToMainBotRejectsDeclaredInternalMainName(t *testing.T) {
	workspace := t.TempDir()
	configPath := filepath.Join(workspace, "config.json")
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = workspace
	cfg.Agents.MainBot = "alpha"
	cfg.Agents.List = []config.AgentConfig{{ID: "alpha", Default: true}, {ID: "main"}}
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	store, err := memory.NewSQLiteStore(filepath.Join(workspace, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for key, agentID := range map[string]string{"opaque-main": "main", "opaque-alpha": "alpha"} {
		scope := json.RawMessage(`{"version":1,"agent_id":"` + agentID + `","channel":"pico","dimensions":["chat"],"values":{"chat":"pico:` + key + `"}}`)
		if err := store.UpsertSessionMeta(ctx, key, scope, nil); err != nil {
			t.Fatal(err)
		}
	}
	_ = store.Close()
	handler := NewHandler(configPath)
	if handler.sessionBelongsToMainBot(ctx, "opaque-main") {
		t.Fatal("a session bound to an internal bot named main must not be treated as the configured main bot")
	}
	if !handler.sessionBelongsToMainBot(ctx, "opaque-alpha") {
		t.Fatal("the configured main bot session must be accepted")
	}
}

func TestSessionSearchFindsChannelAndWorkConversationsOnce(t *testing.T) {
	_, mux, dir := setupChatFeatureTest(t)
	store, err := memory.NewSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	channelKey := session.BuildOpaqueSessionKey("agent:main:telegram:direct:launch-room")
	channelScope, _ := json.Marshal(session.SessionScope{
		Version: session.ScopeVersionV1, AgentID: "main", Channel: "telegram", Account: "default",
		Dimensions: []string{"chat"}, Values: map[string]string{"chat": "direct:launch-room"},
	})
	if err := store.UpsertSessionMeta(ctx, channelKey, channelScope, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.AddFullMessage(ctx, channelKey, providers.Message{
		Role: "user", Content: "Prepare the shared launch plan", AuthorType: "external_participant", AuthorID: "alice",
	}); err != nil {
		t.Fatal(err)
	}
	workKey := "agent:support:work:search-task"
	workScope, _ := json.Marshal(session.SessionScope{
		Version: session.ScopeVersionV1, AgentID: "support", Channel: "delegation",
		Dimensions: []string{"chat"}, Values: map[string]string{"chat": "direct:controller"},
	})
	if err := store.UpsertSessionMeta(ctx, workKey, workScope, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.AddFullMessage(ctx, workKey, providers.Message{
		Role: "assistant", Content: "The shared checklist is complete.", AuthorType: "assistant",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	search := func(query string) []sessionSearchResult {
		t.Helper()
		recorder := performJSONRequest(t, mux, http.MethodGet, "/api/sessions/search?q="+url.QueryEscape(query), nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("search %q = %d %s", query, recorder.Code, recorder.Body.String())
		}
		var results []sessionSearchResult
		if err := json.Unmarshal(recorder.Body.Bytes(), &results); err != nil {
			t.Fatal(err)
		}
		return results
	}
	assertResult := func(query, id string) {
		t.Helper()
		matches := 0
		for _, result := range search(query) {
			if result.ID == id {
				matches++
			}
		}
		if matches != 1 {
			t.Fatalf("search %q returned %d copies of %q, want one", query, matches, id)
		}
	}
	assertResult("shared", channelKey)
	assertResult("shared", workKey)
	assertResult("launch-room", channelKey)

	recorder := performJSONRequest(t, mux, http.MethodGet, "/api/sessions/"+url.PathEscape(channelKey), nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("open channel session = %d %s", recorder.Code, recorder.Body.String())
	}
	var detail struct {
		ConversationKind string               `json:"conversation_kind"`
		Messages         []sessionChatMessage `json:"messages"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.ConversationKind != "channel" || len(detail.Messages) != 1 ||
		detail.Messages[0].Content != "Prepare the shared launch plan" {
		t.Fatalf("channel session detail = %#v", detail)
	}
}

func TestOperatorInstructionRequiresMainBotChannelSession(t *testing.T) {
	workspace := t.TempDir()
	configPath := filepath.Join(workspace, "config.json")
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = workspace
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(workspace, "sessions")
	store, err := memory.NewSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, session := range []struct {
		key, agentID string
	}{
		{"sk_v1_internal_channel", "support"},
		{"sk_v1_main_channel", "main"},
	} {
		scope, _ := json.Marshal(sessionScope(session.agentID))
		if err := store.UpsertSessionMeta(ctx, session.key, scope, nil); err != nil {
			t.Fatal(err)
		}
		if err := store.AddMessage(ctx, session.key, "user", "external request"); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	handler := NewHandler(configPath)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	for _, tt := range []struct {
		key, want string
		status    int
	}{
		{"sk_v1_internal_channel", "support", http.StatusForbidden},
		{"sk_v1_main_channel", "main", http.StatusCreated},
	} {
		recorder := performJSONRequest(t, mux, http.MethodPost, "/api/sessions/"+tt.key+"/instructions",
			map[string]string{"content": "change how the next reply is written"})
		if recorder.Code != tt.status {
			t.Fatalf("instruction for %s = %d %s", tt.want, recorder.Code, recorder.Body.String())
		}
	}
	store, err = memory.OpenSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	messages, err := store.GetTranscript(ctx, "sk_v1_main_channel")
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[1].AuthorType != string(bus.AuthorOperator) ||
		messages[1].DeliveryScope != bus.DeliveryScopeInternalModel {
		t.Fatalf("main bot transcript = %#v", messages)
	}
}

func sessionScope(agentID string) session.SessionScope {
	return session.SessionScope{
		Version: session.ScopeVersionV1, AgentID: agentID, Channel: "telegram", Account: "default",
		Dimensions: []string{"chat"}, Values: map[string]string{"chat": "direct:instruction-test"},
	}
}

func TestBotsListShowsOnlyExternalChannelsForMainBot(t *testing.T) {
	workspace := t.TempDir()
	configPath := filepath.Join(workspace, "config.json")
	cfg := config.DefaultConfig()
	cfg.Agents.Defaults.Workspace = workspace
	cfg.Agents.MainBot = "main"
	cfg.Agents.List = []config.AgentConfig{
		{ID: "main", Default: true, Name: "Main Bot"},
		{ID: "support", Name: "Support Bot"},
	}
	channel := func(channelType string, enabled bool, settings any) *config.Channel {
		raw, err := json.Marshal(settings)
		if err != nil {
			t.Fatal(err)
		}
		return &config.Channel{Enabled: enabled, Type: channelType, Settings: config.RawNode(raw)}
	}
	cfg.Channels = config.ChannelsConfig{
		"telegram": channel("telegram", true, config.TelegramSettings{}),
		"discord":  channel("discord", true, config.DiscordSettings{}),
		"pico":     channel("pico", true, config.PicoSettings{}),
		"offline":  channel("telegram", false, config.TelegramSettings{}),
	}
	if err := config.SaveConfig(configPath, cfg); err != nil {
		t.Fatal(err)
	}

	store, err := delegation.Open(filepath.Join(workspace, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	service := delegation.New(store)
	task, err := service.Create(context.Background(), delegation.CreateRequest{
		Controller: "sk_v1_main", OriginChannel: "telegram", Bot: "support", Instruction: "review launch notes",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Action(context.Background(), task.ID, "pause", task.Version); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()

	handler := NewHandler(configPath)
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	recorder := performJSONRequest(t, mux, http.MethodGet, "/api/bots", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("/api/bots = %d %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Items   []botSummary `json:"items"`
		MainBot string       `json:"main_bot"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Items) != 2 || response.MainBot != "main" {
		t.Fatalf("bots response = %#v", response)
	}
	mainBot, supportBot := response.Items[0], response.Items[1]
	if mainBot.Role != "main" || !slices.Equal(mainBot.Channels, []string{"discord", "telegram"}) {
		t.Fatalf("main bot = %#v", mainBot)
	}
	if supportBot.Role != "internal" || supportBot.Status != "waiting" || supportBot.Waiting != 1 {
		t.Fatalf("support bot = %#v", supportBot)
	}
}
