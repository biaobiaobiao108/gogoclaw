package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/approval"
	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

type inboxItem struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Title        string   `json:"title"`
	Detail       string   `json:"detail,omitempty"`
	Error        string   `json:"error,omitempty"`
	SessionKey   string   `json:"session_key"`
	SessionID    string   `json:"session_id,omitempty"`
	ResourceID   string   `json:"resource_id,omitempty"`
	Version      string   `json:"version"`
	UpdatedAt    string   `json:"updated_at"`
	Read         bool     `json:"read"`
	MessageCount int      `json:"message_count,omitempty"`
	Actions      []string `json:"actions,omitempty"`
}

type botSummary struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	Description string   `json:"description,omitempty"`
	Channels    []string `json:"channels,omitempty"`
	Status      string   `json:"status"`
	Working     int      `json:"working"`
	Waiting     int      `json:"waiting"`
}

func (h *Handler) registerWorkbenchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/inbox", h.handleGetInbox)
	mux.HandleFunc("POST /api/inbox/read", h.handleMarkInboxRead)
	mux.HandleFunc("POST /api/inbox/actions", h.handleInboxAction)
	mux.HandleFunc("GET /api/bots", h.handleListBots)
	mux.HandleFunc("POST /api/sessions/{id}/instructions", h.handleAddOperatorInstruction)
}

func (h *Handler) loadWorkbenchConfig() (*config.Config, error) {
	cfg, err := config.LoadConfig(h.configPath)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func (h *Handler) loadInboxItems(ctx context.Context) ([]inboxItem, error) {
	cfg, err := h.loadWorkbenchConfig()
	if err != nil {
		return nil, err
	}
	dir, err := h.sessionsDir()
	if err != nil {
		return nil, err
	}
	store, err := memory.OpenSQLiteStore(dir)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	reads, err := store.InboxReadVersions(ctx)
	if err != nil {
		return nil, err
	}
	items := []inboxItem{}
	metas, err := store.ListSessionMeta(ctx)
	if err != nil {
		return nil, err
	}
	mainBotID := strings.ToLower(strings.TrimSpace(cfg.Agents.MainBotID()))
	for _, meta := range metas {
		if !sessionHasInboxContent(meta) || len(meta.Scope) == 0 {
			continue
		}
		var scope session.SessionScope
		if json.Unmarshal(meta.Scope, &scope) != nil || !isExternalSessionScope(scope) ||
			!strings.EqualFold(strings.TrimSpace(scope.AgentID), mainBotID) {
			continue
		}
		items = append(items, inboxItem{
			ID: "conversation:" + meta.Key, Kind: "conversation",
			Title: channelConversationTitle(scope), Detail: strings.TrimSpace(meta.Summary),
			SessionKey: meta.Key, SessionID: meta.Key,
			MessageCount: max(meta.Count-meta.Skip, 0),
			Version:      "session:" + strconv.FormatInt(meta.UpdatedAt.UnixNano(), 10),
			UpdatedAt:    meta.UpdatedAt.UTC().Format(time.RFC3339Nano), Actions: []string{"open"},
		})
	}
	snapshots, err := store.ListSessionTurnSnapshots(ctx)
	if err != nil {
		return nil, err
	}
	sessionIDByKey := make(map[string]string, len(snapshots))
	for _, snapshot := range snapshots {
		sessionID := inboxSessionID(snapshot.Scope, snapshot.Key)
		sessionIDByKey[snapshot.Key] = sessionID
		var checkpoint session.TurnCheckpoint
		if err := json.Unmarshal(snapshot.Turn, &checkpoint); err != nil {
			continue
		}
		updated := checkpoint.UpdatedAt
		if updated.IsZero() {
			updated = checkpoint.StartedAt
		}
		if checkpoint.Approval != nil && checkpoint.Approval.Status == approval.StatusPending {
			request := checkpoint.Approval
			version := "turn:" + checkpoint.TurnID + ":" + request.ID
			items = append(items, inboxItem{
				ID: "approval:" + snapshot.Key + ":" + request.ID, Kind: "approval",
				Title: "Approval required", Detail: request.Tool + ": " + request.RiskSummary,
				SessionKey: snapshot.Key, SessionID: sessionID, ResourceID: request.ID, Version: version,
				UpdatedAt: updated.UTC().Format(time.RFC3339Nano), Actions: []string{"approve", "deny"},
			})
		}
		if checkpoint.Status == "interrupted" || checkpoint.Status == "resuming" {
			version := "turn:" + checkpoint.TurnID + ":" + checkpoint.Status
			items = append(items, inboxItem{
				ID: "interruption:" + snapshot.Key + ":" + checkpoint.TurnID, Kind: "interruption",
				Title: "Work interrupted", Detail: checkpoint.EndReason,
				SessionKey: snapshot.Key, SessionID: sessionID, ResourceID: checkpoint.TurnID, Version: version,
				UpdatedAt: updated.UTC().Format(time.RFC3339Nano), Actions: []string{"resume", "stop"},
			})
		}
		seenDeliveries := map[string]bool{}
		allDeliveries := append([]session.TurnDelivery(nil), checkpoint.Deliveries...)
		if checkpoint.Delivery != nil {
			allDeliveries = append(allDeliveries, *checkpoint.Delivery)
		}
		for _, delivery := range allDeliveries {
			if seenDeliveries[delivery.ID] || !failedDeliveryStatus(delivery.Status) {
				continue
			}
			seenDeliveries[delivery.ID] = true
			at := delivery.UpdatedAt
			if at.IsZero() {
				at = updated
			}
			version := delivery.Status + ":" + delivery.ID
			items = append(items, inboxItem{
				ID: "delivery:" + snapshot.Key + ":" + delivery.ID, Kind: "channel_failure",
				Title: "Channel delivery needs confirmation", Detail: delivery.LastError,
				SessionKey: snapshot.Key, SessionID: sessionID, ResourceID: delivery.ID, Version: version,
				UpdatedAt: at.UTC().Format(time.RFC3339Nano),
				Actions:   []string{"inspect"},
			})
		}
	}

	delegationStore, err := delegation.Open(dir)
	if err != nil {
		return nil, err
	}
	defer delegationStore.Close()
	tasks, err := delegationStore.List(ctx, delegation.Filter{Unresolved: true, Limit: 10000})
	if err != nil {
		return nil, err
	}
	for _, task := range tasks {
		if task.State != delegation.StateWaitingUser && task.State != delegation.StateFailed && task.State != delegation.StatePaused {
			continue
		}
		version := "task:" + jsonInt(task.Version) + ":" + string(task.State)
		actions := []string{"open", "cancel"}
		switch task.State {
		case delegation.StateWaitingUser, delegation.StateFailed:
			actions = []string{"open", "retry", "cancel"}
		case delegation.StatePaused:
			actions = []string{"open", "resume", "cancel"}
		}
		items = append(items, inboxItem{
			ID: "work:" + task.ID, Kind: "work", Title: "Work needs attention", Detail: task.Instruction,
			Error: task.Error, SessionKey: task.Controller, SessionID: sessionIDByKey[task.Controller],
			ResourceID: task.ID, Version: version,
			UpdatedAt: task.UpdatedAt.UTC().Format(time.RFC3339Nano), Actions: actions,
		})
	}
	for i := range items {
		items[i].Read = reads[items[i].ID] == items[i].Version
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Read != items[j].Read {
			return !items[i].Read
		}
		return items[i].UpdatedAt > items[j].UpdatedAt
	})
	return items, nil
}

func sessionHasInboxContent(meta memory.SessionMeta) bool {
	if meta.Count > meta.Skip || strings.TrimSpace(meta.Summary) != "" {
		return true
	}
	turn := strings.TrimSpace(string(meta.Turn))
	return turn != "" && turn != "{}" && turn != "null"
}

func inboxSessionID(rawScope json.RawMessage, sessionKey string) string {
	if len(rawScope) > 0 {
		var scope session.SessionScope
		if json.Unmarshal(rawScope, &scope) == nil {
			if sessionID, ok := extractPicoSessionIDFromScope(scope); ok {
				return sessionID
			}
			if strings.TrimSpace(scope.Channel) != "" {
				return sessionKey
			}
		}
	}
	if idx := strings.Index(sessionKey, "pico:"); idx >= 0 {
		if sessionID := strings.TrimSpace(sessionKey[idx+len("pico:"):]); sessionID != "" {
			return sessionID
		}
	}
	return ""
}

func channelConversationTitle(scope session.SessionScope) string {
	parts := []string{strings.ToLower(strings.TrimSpace(scope.Channel))}
	if chat := strings.TrimSpace(scope.Values["chat"]); chat != "" {
		parts = append(parts, chat)
	} else if sender := strings.TrimSpace(scope.Values["sender"]); sender != "" {
		parts = append(parts, sender)
	}
	if account := strings.TrimSpace(scope.Account); account != "" {
		parts = append(parts, account)
	}
	return strings.Join(parts, " · ")
}

func jsonInt(value int64) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func failedDeliveryStatus(status string) bool {
	switch status {
	case "failed", "dead_letter", "delivery_unknown", "unknown":
		return true
	default:
		return false
	}
}

func (h *Handler) handleGetInbox(w http.ResponseWriter, r *http.Request) {
	items, err := h.loadInboxItems(r.Context())
	if err != nil {
		http.Error(w, "failed to read inbox", http.StatusInternalServerError)
		return
	}
	unreadOnly := r.URL.Query().Get("unread_only") == "true" || r.URL.Query().Get("unread_only") == "1"
	visible := make([]inboxItem, 0, len(items))
	for _, item := range items {
		if !unreadOnly || !item.Read {
			visible = append(visible, item)
		}
	}
	writeControlJSON(w, http.StatusOK, map[string]any{"items": visible})
}

func (h *Handler) handleMarkInboxRead(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []struct {
			ID      string `json:"id"`
			Version string `json:"version"`
		} `json:"items"`
	}
	if !decodeControlJSON(w, r, &body) {
		return
	}
	current, err := h.loadInboxItems(r.Context())
	if err != nil {
		http.Error(w, "failed to resolve inbox", http.StatusInternalServerError)
		return
	}
	byID := make(map[string]inboxItem, len(current))
	for _, item := range current {
		byID[item.ID] = item
	}
	for _, requested := range body.Items {
		item, ok := byID[requested.ID]
		if !ok || item.Version != requested.Version {
			http.Error(w, "inbox item changed; refresh before marking it read", http.StatusConflict)
			return
		}
	}
	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions", http.StatusInternalServerError)
		return
	}
	store, err := memory.OpenSQLiteStore(dir)
	if err != nil {
		http.Error(w, "failed to mark inbox read", http.StatusInternalServerError)
		return
	}
	defer store.Close()
	for _, requested := range body.Items {
		if err := store.MarkInboxRead(r.Context(), requested.ID, requested.Version); err != nil {
			http.Error(w, "failed to mark inbox read", http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleListBots(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.loadWorkbenchConfig()
	if err != nil {
		http.Error(w, "failed to read bot configuration", http.StatusInternalServerError)
		return
	}
	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions", http.StatusInternalServerError)
		return
	}
	delegationStore, err := delegation.Open(dir)
	if err != nil {
		http.Error(w, "failed to read bot work", http.StatusInternalServerError)
		return
	}
	defer delegationStore.Close()
	tasks, _ := delegationStore.List(r.Context(), delegation.Filter{Limit: 10000})
	mainID := cfg.Agents.MainBotID()
	main := botSummary{ID: mainID, Name: mainID, Role: "main", Status: "idle"}
	if mainID == "main" {
		main.Name = "Main Bot"
	}
	for _, agent := range cfg.Agents.List {
		if strings.EqualFold(agent.ID, mainID) {
			if strings.TrimSpace(agent.Name) != "" {
				main.Name = agent.Name
			}
			main.Description = agent.Description
		}
	}
	channelNames := make([]string, 0, len(cfg.Channels))
	for name, channel := range cfg.Channels {
		if channel == nil || !channel.Enabled {
			continue
		}
		channelType := strings.TrimSpace(channel.Type)
		if channelType == "" {
			channelType = name
		}
		if !bus.IsExternalMessagingChannel(channelType) {
			continue
		}
		channelNames = append(channelNames, name)
	}
	sort.Strings(channelNames)
	main.Channels = channelNames
	if len(channelNames) > 0 {
		main.Status = "connected"
	}
	result := []botSummary{main}
	for _, agent := range cfg.Agents.List {
		if strings.EqualFold(agent.ID, mainID) || strings.TrimSpace(agent.ID) == "" {
			continue
		}
		item := botSummary{ID: strings.ToLower(agent.ID), Name: agent.Name, Role: "internal", Description: agent.Description, Status: "idle"}
		if item.Name == "" {
			item.Name = item.ID
		}
		for _, task := range tasks {
			if !strings.EqualFold(task.Bot, agent.ID) {
				continue
			}
			switch task.State {
			case delegation.StateRunning:
				item.Working++
			case delegation.StateQueued, delegation.StateAwaitingController, delegation.StateWaitingUser, delegation.StatePaused:
				item.Waiting++
			}
		}
		switch {
		case item.Working > 0:
			item.Status = "working"
		case item.Waiting > 0:
			item.Status = "waiting"
		}
		result = append(result, item)
	}
	writeControlJSON(w, http.StatusOK, map[string]any{"items": result, "main_bot": mainID})
}

func (h *Handler) handleAddOperatorInstruction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if !decodeControlJSON(w, r, &body) {
		return
	}
	body.Content = strings.TrimSpace(body.Content)
	if body.Content == "" {
		http.Error(w, "instruction content is required", http.StatusBadRequest)
		return
	}
	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions", http.StatusInternalServerError)
		return
	}
	store, err := memory.OpenSQLiteStore(dir)
	if err != nil {
		http.Error(w, "failed to open sessions", http.StatusInternalServerError)
		return
	}
	defer store.Close()
	sessionKey := strings.TrimSpace(r.PathValue("id"))
	if !session.IsExplicitSessionKey(sessionKey) {
		ref, refErr := h.findPicoJSONLSession(dir, sessionKey)
		if refErr != nil || ref.Storage != "sqlite" {
			http.Error(w, "channel session not found", http.StatusNotFound)
			return
		}
		sessionKey = ref.Key
	}
	meta, err := store.GetSessionMeta(r.Context(), sessionKey)
	if err != nil {
		http.Error(w, "failed to read session", http.StatusInternalServerError)
		return
	}
	var scope session.SessionScope
	if err := json.Unmarshal(meta.Scope, &scope); err != nil || !isExternalSessionScope(scope) {
		http.Error(w, "internal instructions require a channel session", http.StatusBadRequest)
		return
	}
	if !h.sessionBelongsToMainBot(r.Context(), sessionKey) {
		http.Error(w, "internal instructions require the Main Bot channel conversation", http.StatusForbidden)
		return
	}
	message := providersMessageForOperator(body.Content)
	if err := store.AddFullMessage(r.Context(), sessionKey, message); err != nil {
		http.Error(w, "failed to add instruction", http.StatusInternalServerError)
		return
	}
	writeControlJSON(w, http.StatusCreated, map[string]string{"session_key": sessionKey})
}

func isExternalSessionScope(scope session.SessionScope) bool {
	channel := strings.TrimSpace(scope.Channel)
	return channel != "" && channel != "pico" && channel != "delegation" && channel != "system"
}

func providersMessageForOperator(content string) providers.Message {
	return providers.Message{Role: "user", Content: content, AuthorType: string(bus.AuthorOperator), AuthorID: "operator", DeliveryScope: bus.DeliveryScopeInternalModel}
}
