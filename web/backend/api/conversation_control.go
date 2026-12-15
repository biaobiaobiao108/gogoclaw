package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
)

type controlSession struct {
	ID         string `json:"id"`
	Key        string `json:"key"`
	Title      string `json:"title"`
	Controller bool   `json:"controller"`
}

func (h *Handler) registerConversationControlRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/control/sessions", h.handleControlSessions)
	mux.HandleFunc("POST /api/control/controllers", h.handleSetControlController)
	mux.HandleFunc("POST /api/control/links", h.handleAttachControlTarget)
	mux.HandleFunc("GET /api/control/tasks", h.handleListControlTasks)
	mux.HandleFunc("GET /api/control/tasks/{id}", h.handleGetControlTask)
	mux.HandleFunc("GET /api/control/tasks/{id}/events", h.handleControlTaskEvents)
	mux.HandleFunc("POST /api/control/tasks/{id}/actions", h.handleControlTaskAction)
	mux.HandleFunc("POST /api/control/tasks/{id}/takeover", h.handleControlTaskTakeover)
}

func decodeControlJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return false
	}
	return true
}

func writeControlJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func controlError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, delegation.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, delegation.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, delegation.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, delegation.ErrVersion), errors.Is(err, delegation.ErrNotReady):
		status = http.StatusConflict
	}
	if status == http.StatusInternalServerError {
		http.Error(w, "conversation task operation failed", status)
		return
	}
	http.Error(w, err.Error(), status)
}

func (h *Handler) withControlService(ctx context.Context, fn func(context.Context, *delegation.Service) error) error {
	dir, err := h.sessionsDir()
	if err != nil {
		return err
	}
	store, err := delegation.Open(dir)
	if err != nil {
		return err
	}
	defer store.Close()
	return fn(ctx, delegation.New(store))
}

func (h *Handler) controlSessions(ctx context.Context) ([]controlSession, error) {
	dir, err := h.sessionsDir()
	if err != nil {
		return nil, err
	}
	store, err := memory.OpenSQLiteStore(dir)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	delegationStore, err := delegation.Open(dir)
	if err != nil {
		return nil, err
	}
	defer delegationStore.Close()
	items, err := store.ListPicoSessionPage(ctx, "pico:", false, "", "", "main", nil, -1)
	if err != nil {
		return nil, err
	}
	result := make([]controlSession, 0, len(items))
	for _, item := range items {
		title := item.ID
		if item.UIMeta != nil {
			var meta struct {
				Title string `json:"title"`
			}
			if json.Unmarshal(item.UIMeta, &meta) == nil && strings.TrimSpace(meta.Title) != "" {
				title = meta.Title
			}
		}
		isController, err := delegationStore.IsController(ctx, item.Key)
		if err != nil {
			return nil, err
		}
		result = append(result, controlSession{ID: item.ID, Key: item.Key, Title: title, Controller: isController})
	}
	return result, nil
}

func (h *Handler) sessionBelongsToMainBot(ctx context.Context, key string) bool {
	dir, err := h.sessionsDir()
	if err != nil {
		return false
	}
	store, err := memory.OpenSQLiteStore(dir)
	if err != nil {
		return false
	}
	defer store.Close()
	meta, err := store.GetSessionMeta(ctx, key)
	if err != nil || len(meta.Scope) == 0 {
		return false
	}
	var scope map[string]any
	if json.Unmarshal(meta.Scope, &scope) != nil {
		return false
	}
	mainBot := "main"
	if cfg, cfgErr := config.LoadConfig(h.configPath); cfgErr == nil {
		mainBot = cfg.Agents.MainBotID()
	}
	agentID := ""
	if value, ok := scope["agent_id"].(string); ok {
		agentID = strings.ToLower(strings.TrimSpace(value))
	}
	return agentID == "" || agentID == mainBot
}

func (h *Handler) requireControlWorkSession(ctx context.Context, key string) error {
	sessions, err := h.controlSessions(ctx)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.Key == key {
			if !h.sessionBelongsToMainBot(ctx, key) {
				return delegation.ErrForbidden
			}
			return nil
		}
	}
	return delegation.ErrForbidden
}

func (h *Handler) handleControlSessions(w http.ResponseWriter, r *http.Request) {
	items, err := h.controlSessions(r.Context())
	if err != nil {
		controlError(w, err)
		return
	}
	writeControlJSON(w, http.StatusOK, items)
}

func (h *Handler) handleSetControlController(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Session string `json:"session_key"`
	}
	if !decodeControlJSON(w, r, &body) {
		return
	}
	if err := h.requireControlWorkSession(r.Context(), body.Session); err != nil {
		controlError(w, err)
		return
	}
	err := h.withControlService(r.Context(), func(ctx context.Context, service *delegation.Service) error {
		return service.SetController(ctx, body.Session)
	})
	if err != nil {
		controlError(w, err)
		return
	}
	writeControlJSON(w, http.StatusCreated, map[string]string{"session_key": body.Session})
}

func (h *Handler) handleAttachControlTarget(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Controller string `json:"controller_key"`
		Target     string `json:"target_key"`
	}
	if !decodeControlJSON(w, r, &body) {
		return
	}
	sessions, err := h.controlSessions(r.Context())
	if err != nil {
		controlError(w, err)
		return
	}
	valid := map[string]bool{}
	targetLabel := body.Target
	for _, session := range sessions {
		valid[session.Key] = true
		if session.Key == body.Target {
			targetLabel = session.Title
		}
	}
	if !valid[body.Controller] || !valid[body.Target] {
		controlError(w, delegation.ErrForbidden)
		return
	}
	if !h.sessionBelongsToMainBot(r.Context(), body.Controller) {
		controlError(w, delegation.ErrForbidden)
		return
	}
	err = h.withControlService(r.Context(), func(ctx context.Context, service *delegation.Service) error {
		return service.Attach(ctx, body.Controller, body.Target, targetLabel)
	})
	if err != nil {
		controlError(w, err)
		return
	}
	writeControlJSON(w, http.StatusCreated, map[string]string{"controller_key": body.Controller, "target_key": body.Target})
}

func (h *Handler) handleListControlTasks(w http.ResponseWriter, r *http.Request) {
	filter := delegation.Filter{Controller: r.URL.Query().Get("controller"), Target: r.URL.Query().Get("target"), NeedUser: r.URL.Query().Get("need_user") == "true"}
	var items []delegation.Task
	err := h.withControlService(r.Context(), func(ctx context.Context, service *delegation.Service) error {
		var err error
		items, err = service.List(ctx, filter)
		return err
	})
	if err != nil {
		controlError(w, err)
		return
	}
	writeControlJSON(w, http.StatusOK, items)
}

func (h *Handler) handleGetControlTask(w http.ResponseWriter, r *http.Request) {
	var task delegation.Task
	err := h.withControlService(r.Context(), func(ctx context.Context, service *delegation.Service) error {
		var err error
		task, err = service.Get(ctx, r.PathValue("id"))
		return err
	})
	if err != nil {
		controlError(w, err)
		return
	}
	writeControlJSON(w, http.StatusOK, task)
}

func (h *Handler) handleControlTaskEvents(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	var items []delegation.Event
	err := h.withControlService(r.Context(), func(ctx context.Context, service *delegation.Service) error {
		var err error
		items, err = service.Events(ctx, r.PathValue("id"), after)
		return err
	})
	if err != nil {
		controlError(w, err)
		return
	}
	writeControlJSON(w, http.StatusOK, items)
}

func (h *Handler) handleControlTaskAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action  string `json:"action"`
		Version int64  `json:"version"`
	}
	if !decodeControlJSON(w, r, &body) {
		return
	}
	var task delegation.Task
	err := h.withControlService(r.Context(), func(ctx context.Context, service *delegation.Service) error {
		var err error
		task, err = service.Action(ctx, r.PathValue("id"), body.Action, body.Version)
		return err
	})
	if err != nil {
		controlError(w, err)
		return
	}
	writeControlJSON(w, http.StatusOK, task)
}

func (h *Handler) handleControlTaskTakeover(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int64 `json:"version"`
	}
	if !decodeControlJSON(w, r, &body) {
		return
	}
	var task delegation.Task
	err := h.withControlService(r.Context(), func(ctx context.Context, service *delegation.Service) error {
		current, err := service.Get(ctx, r.PathValue("id"))
		if err != nil {
			return err
		}
		task, err = service.Takeover(ctx, current.Controller, current.Target, body.Version)
		return err
	})
	if err != nil {
		controlError(w, err)
		return
	}
	writeControlJSON(w, http.StatusOK, task)
}
