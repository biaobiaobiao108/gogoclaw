package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/approval"
	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

type botSummary struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Role           string   `json:"role"`
	Avatar         string   `json:"avatar,omitempty"`
	Description    string   `json:"description,omitempty"`
	Channels       []string `json:"channels,omitempty"`
	Archived       bool     `json:"archived,omitempty"`
	Status         string   `json:"status"`
	Working        int      `json:"working"`
	Waiting        int      `json:"waiting"`
	Failed         int      `json:"failed"`
	EffectiveModel string   `json:"effective_model,omitempty"`
	ModelInherited bool     `json:"model_inherited,omitempty"`
	ModelAvailable bool     `json:"model_available"`
}

type botDetail struct {
	ID             string                   `json:"id"`
	Name           string                   `json:"name"`
	Role           string                   `json:"role"`
	Avatar         string                   `json:"avatar,omitempty"`
	Description    string                   `json:"description,omitempty"`
	Instructions   string                   `json:"instructions,omitempty"`
	Model          *config.AgentModelConfig `json:"model,omitempty"`
	Tools          []string                 `json:"tools"`
	Skills         []string                 `json:"skills"`
	Channels       []string                 `json:"channels,omitempty"`
	Archived       bool                     `json:"archived"`
	Status         string                   `json:"status"`
	Working        int                      `json:"working"`
	Waiting        int                      `json:"waiting"`
	Failed         int                      `json:"failed"`
	EffectiveModel string                   `json:"effective_model,omitempty"`
	ModelInherited bool                     `json:"model_inherited"`
	ModelAvailable bool                     `json:"model_available"`
}

type botCreateRequest struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Avatar       string          `json:"avatar"`
	Description  string          `json:"description"`
	Instructions string          `json:"instructions"`
	Model        json.RawMessage `json:"model"`
	Tools        json.RawMessage `json:"tools"`
	Skills       json.RawMessage `json:"skills"`
}

type botPatchRequest struct {
	ID           *string         `json:"id"`
	Name         *string         `json:"name"`
	Avatar       *string         `json:"avatar"`
	Description  *string         `json:"description"`
	Instructions *string         `json:"instructions"`
	Model        json.RawMessage `json:"model"`
	Tools        json.RawMessage `json:"tools"`
	Skills       json.RawMessage `json:"skills"`
}

type botActivity struct {
	working int
	waiting int
	failed  int
}

type botRuntimeData struct {
	cfg        *config.Config
	mainID     string
	metas      []memory.SessionMeta
	snapshots  []memory.SessionTurnSnapshot
	tasks      []delegation.Task
	agentByKey map[string]string
	activity   map[string]*botActivity
}

func (h *Handler) registerBotRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/bots", h.handleListBots)
	mux.HandleFunc("GET /api/bots/{id}", h.handleGetBot)
	mux.HandleFunc("POST /api/bots", h.handleCreateBot)
	mux.HandleFunc("PATCH /api/bots/{id}", h.handleUpdateBot)
	mux.HandleFunc("POST /api/bots/{id}/archive", h.handleArchiveBot)
	mux.HandleFunc("POST /api/bots/{id}/restore", h.handleRestoreBot)
}

func (h *Handler) mainBotID() string {
	cfg, err := config.LoadConfig(h.configPath)
	if err != nil {
		return "main"
	}
	return cfg.Agents.MainBotID()
}

func normalizeBotID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

func (h *Handler) loadBotRuntimeData(ctx context.Context, cfg *config.Config) (*botRuntimeData, error) {
	dir, err := h.sessionsDir()
	if err != nil {
		return nil, err
	}
	data := &botRuntimeData{
		cfg:        cfg,
		mainID:     cfg.Agents.MainBotID(),
		metas:      []memory.SessionMeta{},
		snapshots:  []memory.SessionTurnSnapshot{},
		tasks:      []delegation.Task{},
		agentByKey: map[string]string{},
		activity:   map[string]*botActivity{},
	}
	data.ensureBot(data.mainID)
	for _, agent := range cfg.Agents.List {
		if id := normalizeBotID(agent.ID); id != "" {
			data.ensureBot(id)
		}
	}

	store, err := memory.OpenSQLiteStore(dir)
	if err == nil {
		defer store.Close()
		data.metas, err = store.ListSessionMeta(ctx)
		if err != nil {
			return nil, err
		}
		data.snapshots, err = store.ListSessionTurnSnapshots(ctx)
		if err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	for _, meta := range data.metas {
		data.agentByKey[meta.Key] = sessionAgentID(meta.Scope, meta.Key, data.mainID)
	}
	for _, snapshot := range data.snapshots {
		agentID := data.agentByKey[snapshot.Key]
		if agentID == "" {
			agentID = sessionAgentID(snapshot.Scope, snapshot.Key, data.mainID)
			data.agentByKey[snapshot.Key] = agentID
		}
		activity := data.ensureBot(agentID)
		var checkpoint session.TurnCheckpoint
		if json.Unmarshal(snapshot.Turn, &checkpoint) != nil {
			continue
		}
		counted := false
		if checkpoint.Approval != nil && checkpoint.Approval.Status == approval.StatusPending {
			activity.waiting++
			counted = true
		}
		if !counted {
			switch strings.ToLower(strings.TrimSpace(checkpoint.Status)) {
			case "running":
				activity.working++
			case "failed":
				activity.failed++
			case "interrupted", "resuming", "awaiting_approval", "ready_to_resume", "waiting_user":
				activity.waiting++
			}
		}
	}

	delegationStore, err := delegation.Open(dir)
	if err != nil {
		return nil, err
	}
	defer delegationStore.Close()
	data.tasks, err = delegationStore.List(ctx, delegation.Filter{Limit: 10000})
	if err != nil {
		return nil, err
	}
	for _, task := range data.tasks {
		if delegationTaskTerminal(task.State) {
			continue
		}
		owner := data.taskOwner(task)
		activity := data.ensureBot(owner)
		switch task.State {
		case delegation.StateQueued, delegation.StateRunning, delegation.StateAwaitingController:
			activity.working++
		case delegation.StateWaitingUser, delegation.StatePaused:
			activity.waiting++
		case delegation.StateFailed:
			activity.failed++
		}
	}
	return data, nil
}

func (d *botRuntimeData) ensureBot(id string) *botActivity {
	id = normalizeBotID(id)
	if id == "" {
		id = "main"
	}
	activity, ok := d.activity[id]
	if !ok {
		activity = &botActivity{}
		d.activity[id] = activity
	}
	return activity
}

func (d *botRuntimeData) taskOwner(task delegation.Task) string {
	if id := normalizeBotID(task.Bot); id != "" {
		return id
	}
	if id := normalizeBotID(task.Executor); id != "" {
		return id
	}
	if id := d.agentByKey[task.Target]; id != "" {
		return id
	}
	if id := session.ResolveAgentID(nil, task.Target); id != "" {
		return normalizeBotID(id)
	}
	if id := d.agentByKey[task.Controller]; id != "" {
		return id
	}
	if id := session.ResolveAgentID(nil, task.Controller); id != "" {
		return normalizeBotID(id)
	}
	return d.mainID
}

func delegationTaskTerminal(state delegation.State) bool {
	switch state {
	case delegation.StateCompleted, delegation.StateStopped:
		return true
	default:
		return false
	}
}

func sessionAgentID(rawScope json.RawMessage, sessionKey, mainBotID string) string {
	if len(rawScope) > 0 {
		var scope session.SessionScope
		if json.Unmarshal(rawScope, &scope) == nil {
			if id := normalizeBotID(scope.AgentID); id != "" {
				return id
			}
		}
	}
	if id := normalizeBotID(session.ResolveAgentID(nil, sessionKey)); id != "" {
		return id
	}
	if id := normalizeBotID(mainBotID); id != "" {
		return id
	}
	return "main"
}

func (h *Handler) handleListBots(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.loadWorkbenchConfig()
	if err != nil {
		http.Error(w, "failed to read bot configuration", http.StatusInternalServerError)
		return
	}
	data, err := h.loadBotRuntimeData(r.Context(), cfg)
	if err != nil {
		http.Error(w, "failed to read bot activity", http.StatusInternalServerError)
		return
	}
	archivedOnly := r.URL.Query().Get("archived") == "1" || r.URL.Query().Get("archived") == "true"
	result := make([]botSummary, 0, len(cfg.Agents.List)+1)
	if !archivedOnly {
		mainCfg := botAgentConfig(cfg, data.mainID)
		result = append(result, data.botSummary(mainCfg, "main", botChannelNames(cfg)))
	}
	for _, agent := range cfg.Agents.List {
		id := normalizeBotID(agent.ID)
		if id == "" || id == data.mainID || agent.Archived != archivedOnly {
			continue
		}
		item := data.botSummary(&agent, "internal", nil)
		result = append(result, item)
	}
	writeControlJSON(w, http.StatusOK, map[string]any{"items": result, "main_bot": data.mainID})
}

func (h *Handler) handleGetBot(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.loadWorkbenchConfig()
	if err != nil {
		http.Error(w, "failed to read bot configuration", http.StatusInternalServerError)
		return
	}
	data, err := h.loadBotRuntimeData(r.Context(), cfg)
	if err != nil {
		http.Error(w, "failed to read bot activity", http.StatusInternalServerError)
		return
	}
	id := normalizeBotID(r.PathValue("id"))
	agent, role, ok := findBotAgent(cfg, id)
	if !ok {
		http.Error(w, "bot not found", http.StatusNotFound)
		return
	}
	writeControlJSON(w, http.StatusOK, data.botDetail(agent, role, botChannelNames(cfg)))
}

func (h *Handler) handleCreateBot(w http.ResponseWriter, r *http.Request) {
	var req botCreateRequest
	if !decodeControlJSON(w, r, &req) {
		return
	}
	id := normalizeBotID(req.ID)
	if !config.ValidBotID(id) {
		http.Error(w, "bot id must use 1-32 lowercase letters, numbers, hyphens, or underscores", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		http.Error(w, "bot name is required", http.StatusBadRequest)
		return
	}
	avatar := strings.TrimSpace(req.Avatar)
	if !config.ValidBotAvatar(avatar) {
		http.Error(w, "unknown bot avatar", http.StatusBadRequest)
		return
	}
	model, _, err := parseBotModel(req.Model)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	tools, _, err := parseBotStringList(req.Tools, true)
	if err != nil {
		http.Error(w, fmt.Sprintf("tools: %v", err), http.StatusBadRequest)
		return
	}
	skills, _, err := parseBotStringList(req.Skills, false)
	if err != nil {
		http.Error(w, fmt.Sprintf("skills: %v", err), http.StatusBadRequest)
		return
	}

	h.configMu.Lock()
	defer h.configMu.Unlock()
	cfg, err := config.LoadConfig(h.configPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to load config: %v", err), http.StatusInternalServerError)
		return
	}
	if id == cfg.Agents.MainBotID() || findAgentIndex(cfg, id) >= 0 {
		http.Error(w, "bot id already exists", http.StatusConflict)
		return
	}
	materializeMainBot(cfg)
	agent := config.AgentConfig{
		ID:           id,
		Name:         name,
		Avatar:       avatar,
		Description:  strings.TrimSpace(req.Description),
		Instructions: req.Instructions,
		Model:        model,
		Tools:        tools,
		Skills:       skills,
	}
	cfg.Agents.List = append(cfg.Agents.List, agent)
	if !saveBotConfig(w, h, cfg) {
		return
	}
	h.recordBotChange(r.Context(), id)

	data, err := h.loadBotRuntimeData(r.Context(), cfg)
	if err != nil {
		http.Error(w, "failed to read bot activity", http.StatusInternalServerError)
		return
	}
	writeControlJSON(w, http.StatusCreated, data.botDetail(&agent, "internal", nil))
}

func (h *Handler) handleUpdateBot(w http.ResponseWriter, r *http.Request) {
	id := normalizeBotID(r.PathValue("id"))
	var req botPatchRequest
	if !decodeControlJSON(w, r, &req) {
		return
	}
	if req.ID != nil && normalizeBotID(*req.ID) != id {
		http.Error(w, "bot id cannot be changed", http.StatusBadRequest)
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		http.Error(w, "bot name is required", http.StatusBadRequest)
		return
	}
	if req.Avatar != nil && !config.ValidBotAvatar(strings.TrimSpace(*req.Avatar)) {
		http.Error(w, "unknown bot avatar", http.StatusBadRequest)
		return
	}
	model, modelProvided, err := parseBotModel(req.Model)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	tools, toolsProvided, err := parseBotStringList(req.Tools, true)
	if err != nil {
		http.Error(w, fmt.Sprintf("tools: %v", err), http.StatusBadRequest)
		return
	}
	skills, skillsProvided, err := parseBotStringList(req.Skills, false)
	if err != nil {
		http.Error(w, fmt.Sprintf("skills: %v", err), http.StatusBadRequest)
		return
	}

	h.configMu.Lock()
	defer h.configMu.Unlock()
	cfg, err := config.LoadConfig(h.configPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to load config: %v", err), http.StatusInternalServerError)
		return
	}
	mainID := cfg.Agents.MainBotID()
	index := findAgentIndex(cfg, id)
	if index < 0 && id == mainID {
		materializeMainBot(cfg)
		index = findAgentIndex(cfg, id)
	}
	if index < 0 {
		http.Error(w, "bot not found", http.StatusNotFound)
		return
	}
	agent := &cfg.Agents.List[index]
	if agent.Archived {
		http.Error(w, "archived bot must be restored before editing", http.StatusConflict)
		return
	}
	if req.Name != nil {
		agent.Name = strings.TrimSpace(*req.Name)
	}
	if req.Avatar != nil {
		agent.Avatar = strings.TrimSpace(*req.Avatar)
	}
	if req.Description != nil {
		agent.Description = strings.TrimSpace(*req.Description)
	}
	if req.Instructions != nil {
		agent.Instructions = *req.Instructions
	}
	if modelProvided {
		agent.Model = model
	}
	if toolsProvided {
		agent.Tools = tools
	}
	if skillsProvided {
		agent.Skills = skills
	}
	if !saveBotConfig(w, h, cfg) {
		return
	}
	h.recordBotChange(r.Context(), id)

	data, err := h.loadBotRuntimeData(r.Context(), cfg)
	if err != nil {
		http.Error(w, "failed to read bot activity", http.StatusInternalServerError)
		return
	}
	role := "internal"
	channels := []string(nil)
	if id == data.mainID {
		role = "main"
		channels = botChannelNames(cfg)
	}
	writeControlJSON(w, http.StatusOK, data.botDetail(agent, role, channels))
}

func (h *Handler) handleArchiveBot(w http.ResponseWriter, r *http.Request) {
	h.setBotArchived(w, r, true)
}

func (h *Handler) handleRestoreBot(w http.ResponseWriter, r *http.Request) {
	h.setBotArchived(w, r, false)
}

func (h *Handler) setBotArchived(w http.ResponseWriter, r *http.Request, archived bool) {
	id := normalizeBotID(r.PathValue("id"))
	h.configMu.Lock()
	defer h.configMu.Unlock()
	cfg, err := config.LoadConfig(h.configPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to load config: %v", err), http.StatusInternalServerError)
		return
	}
	mainID := cfg.Agents.MainBotID()
	if id == mainID {
		http.Error(w, "the Main Bot cannot be archived", http.StatusBadRequest)
		return
	}
	index := findAgentIndex(cfg, id)
	if index < 0 {
		http.Error(w, "bot not found", http.StatusNotFound)
		return
	}
	agent := &cfg.Agents.List[index]
	if archived {
		if !agent.Archived {
			reason, err := h.botArchiveBlockReason(r.Context(), cfg, id)
			if err != nil {
				http.Error(w, "failed to check bot activity", http.StatusInternalServerError)
				return
			}
			if reason != "" {
				http.Error(w, reason, http.StatusConflict)
				return
			}
			agent.Archived = true
		}
	} else {
		agent.Archived = false
	}
	if !saveBotConfig(w, h, cfg) {
		return
	}
	h.recordBotChange(r.Context(), id)
	data, err := h.loadBotRuntimeData(r.Context(), cfg)
	if err != nil {
		http.Error(w, "failed to read bot activity", http.StatusInternalServerError)
		return
	}
	writeControlJSON(w, http.StatusOK, data.botDetail(agent, "internal", nil))
}

func (h *Handler) botArchiveBlockReason(ctx context.Context, cfg *config.Config, botID string) (string, error) {
	for name, channel := range cfg.Channels {
		if channel == nil {
			continue
		}
		for _, allowed := range channel.InternalBots {
			if normalizeBotID(allowed) == botID {
				return fmt.Sprintf("bot is still enabled by channel %s", name), nil
			}
		}
	}
	data, err := h.loadBotRuntimeData(ctx, cfg)
	if err != nil {
		return "", err
	}
	activity := data.ensureBot(botID)
	if activity.waiting > 0 || activity.failed > 0 {
		return "bot has unresolved work or approval requests", nil
	}
	for _, task := range data.tasks {
		if delegationTaskTerminal(task.State) {
			continue
		}
		if data.taskOwner(task) == botID {
			return "bot has unresolved work", nil
		}
	}
	return "", nil
}

func (h *Handler) recordBotChange(ctx context.Context, botID string) {
	h.recordResourceChange(ctx, "bot", botID, "config")
	h.recordResourceChange(ctx, "work", "", "config")
	h.recordResourceChange(ctx, "inbox", "", "config")
}

func saveBotConfig(w http.ResponseWriter, h *Handler, cfg *config.Config) bool {
	if errs := validateConfig(cfg); len(errs) > 0 {
		writeControlJSON(w, http.StatusBadRequest, map[string]any{
			"status": "validation_error",
			"errors": errs,
		})
		return false
	}
	if err := config.SaveConfig(h.configPath, cfg); err != nil {
		http.Error(w, fmt.Sprintf("failed to save config: %v", err), http.StatusInternalServerError)
		return false
	}
	return true
}

func materializeMainBot(cfg *config.Config) {
	if cfg == nil {
		return
	}
	mainID := cfg.Agents.MainBotID()
	if findAgentIndex(cfg, mainID) >= 0 {
		return
	}
	name := "Main Bot"
	if mainID != "main" {
		name = mainID
	}
	cfg.Agents.List = append([]config.AgentConfig{{
		ID:      mainID,
		Default: true,
		Name:    name,
	}}, cfg.Agents.List...)
	if strings.TrimSpace(cfg.Agents.MainBot) == "" {
		cfg.Agents.MainBot = mainID
	}
}

func findAgentIndex(cfg *config.Config, id string) int {
	if cfg == nil {
		return -1
	}
	id = normalizeBotID(id)
	for i := range cfg.Agents.List {
		if normalizeBotID(cfg.Agents.List[i].ID) == id {
			return i
		}
	}
	return -1
}

func findBotAgent(cfg *config.Config, id string) (*config.AgentConfig, string, bool) {
	if cfg == nil {
		return nil, "", false
	}
	mainID := cfg.Agents.MainBotID()
	id = normalizeBotID(id)
	if index := findAgentIndex(cfg, id); index >= 0 {
		role := "internal"
		if id == mainID {
			role = "main"
		}
		agent := cfg.Agents.List[index]
		return &agent, role, true
	}
	if id == mainID {
		name := "Main Bot"
		if mainID != "main" {
			name = mainID
		}
		return &config.AgentConfig{ID: mainID, Default: true, Name: name}, "main", true
	}
	return nil, "", false
}

func botAgentConfig(cfg *config.Config, id string) *config.AgentConfig {
	agent, _, ok := findBotAgent(cfg, id)
	if !ok {
		return &config.AgentConfig{ID: normalizeBotID(id)}
	}
	return agent
}

func botChannelNames(cfg *config.Config) []string {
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
	return channelNames
}

func botModelSettings(cfg *config.Config, agent *config.AgentConfig) (effective string, inherited, available bool) {
	if agent != nil && agent.Model != nil && strings.TrimSpace(agent.Model.Primary) != "" {
		effective = strings.TrimSpace(agent.Model.Primary)
		inherited = false
	} else {
		effective = strings.TrimSpace(cfg.Agents.Defaults.ModelName)
		inherited = true
	}
	if effective == "" {
		return effective, inherited, false
	}
	for _, model := range cfg.ModelList {
		if model != nil && model.IsEnabled() && !model.IsVirtual() && model.ModelName == effective && hasModelConfiguration(model) {
			return effective, inherited, true
		}
	}
	return effective, inherited, false
}

func deriveBotStatus(activity *botActivity, modelAvailable bool) string {
	if activity != nil {
		switch {
		case activity.waiting > 0:
			return "waiting"
		case activity.failed > 0:
			return "failed"
		case activity.working > 0:
			return "running"
		}
	}
	if !modelAvailable {
		return "unavailable"
	}
	return "idle"
}

func (d *botRuntimeData) botSummary(agent *config.AgentConfig, role string, channels []string) botSummary {
	if agent == nil {
		agent = &config.AgentConfig{}
	}
	id := normalizeBotID(agent.ID)
	name := strings.TrimSpace(agent.Name)
	if name == "" {
		name = id
	}
	if role == "main" && name == "main" {
		name = "Main Bot"
	}
	effective, inherited, available := botModelSettings(d.cfg, agent)
	activity := d.ensureBot(id)
	return botSummary{
		ID:             id,
		Name:           name,
		Role:           role,
		Avatar:         agent.Avatar,
		Description:    agent.Description,
		Channels:       channels,
		Archived:       agent.Archived,
		Status:         deriveBotStatus(activity, available),
		Working:        activity.working,
		Waiting:        activity.waiting,
		Failed:         activity.failed,
		EffectiveModel: effective,
		ModelInherited: inherited,
		ModelAvailable: available,
	}
}

func (d *botRuntimeData) botDetail(agent *config.AgentConfig, role string, channels []string) botDetail {
	if agent == nil {
		agent = &config.AgentConfig{}
	}
	summary := d.botSummary(agent, role, channels)
	return botDetail{
		ID:             summary.ID,
		Name:           summary.Name,
		Role:           summary.Role,
		Avatar:         summary.Avatar,
		Description:    summary.Description,
		Instructions:   agent.Instructions,
		Model:          agent.Model,
		Tools:          cloneBotList(agent.Tools),
		Skills:         cloneBotList(agent.Skills),
		Channels:       channels,
		Archived:       summary.Archived,
		Status:         summary.Status,
		Working:        summary.Working,
		Waiting:        summary.Waiting,
		Failed:         summary.Failed,
		EffectiveModel: summary.EffectiveModel,
		ModelInherited: summary.ModelInherited,
		ModelAvailable: summary.ModelAvailable,
	}
}

func cloneBotList(values []string) []string {
	if values == nil {
		return nil
	}
	return append(make([]string, 0, len(values)), values...)
}

func parseBotModel(raw json.RawMessage) (*config.AgentModelConfig, bool, error) {
	if len(raw) == 0 {
		return nil, false, nil
	}
	if strings.TrimSpace(string(raw)) == "null" {
		return nil, true, nil
	}
	var model config.AgentModelConfig
	if err := json.Unmarshal(raw, &model); err != nil {
		return nil, true, fmt.Errorf("model must be a model name or {primary, fallbacks}")
	}
	model.Primary = strings.TrimSpace(model.Primary)
	if model.Primary == "" {
		return nil, true, fmt.Errorf("model.primary is required")
	}
	return &model, true, nil
}

func parseBotStringList(raw json.RawMessage, lowercase bool) ([]string, bool, error) {
	if len(raw) == 0 {
		return nil, false, nil
	}
	if strings.TrimSpace(string(raw)) == "null" {
		return nil, true, nil
	}
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, true, fmt.Errorf("must be a list of names or null")
	}
	if values == nil {
		values = make([]string, 0)
	}
	seen := make(map[string]struct{}, len(values))
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if lowercase {
			value = strings.ToLower(value)
		}
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	return normalized, true, nil
}
