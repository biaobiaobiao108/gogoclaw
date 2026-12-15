package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
)

type resourceInvalidation struct {
	Resource   string `json:"resource"`
	ResourceID string `json:"resource_id,omitempty"`
}

func (h *Handler) registerChangeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/changes", h.handleGetChanges)
	mux.HandleFunc("GET /api/changes/stream", h.handleChangeStream)
}

func (h *Handler) recordResourceChange(ctx context.Context, resource, resourceID, version string) {
	dir, err := h.sessionsDir()
	if err == nil {
		var store *memory.SQLiteStore
		store, err = memory.OpenSQLiteStore(dir)
		if err == nil {
			defer store.Close()
			err = store.RecordResourceChange(ctx, resource, resourceID, version)
		}
	}
	if err != nil {
		logger.WarnCF("api", "Failed to record resource invalidation", map[string]any{
			"resource": resource, "resource_id": resourceID, "error": err.Error(),
		})
	}
}

func parseChangeCursor(r *http.Request) (int64, bool) {
	raw := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get("after"))
	}
	if raw == "" {
		return 0, false
	}
	cursor, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || cursor < 0 {
		return 0, false
	}
	return cursor, true
}

func (h *Handler) handleGetChanges(w http.ResponseWriter, r *http.Request) {
	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions", http.StatusInternalServerError)
		return
	}
	store, err := memory.OpenSQLiteStore(dir)
	if err != nil {
		http.Error(w, "failed to read changes", http.StatusInternalServerError)
		return
	}
	defer store.Close()
	cursor, hasCursor := parseChangeCursor(r)
	latest, _ := store.LatestResourceCursor(r.Context())
	if !hasCursor {
		writeControlJSON(w, http.StatusOK, map[string]any{"cursor": latest, "items": []any{}})
		return
	}
	items, err := store.ResourceChangesAfter(r.Context(), cursor, 500)
	if err != nil {
		http.Error(w, "failed to read changes", http.StatusInternalServerError)
		return
	}
	writeControlJSON(w, http.StatusOK, map[string]any{"cursor": latest, "items": items})
}

func (h *Handler) handleChangeStream(w http.ResponseWriter, r *http.Request) {
	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions", http.StatusInternalServerError)
		return
	}
	store, err := memory.OpenSQLiteStore(dir)
	if err != nil {
		http.Error(w, "failed to open change stream", http.StatusInternalServerError)
		return
	}
	defer store.Close()
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is unavailable", http.StatusInternalServerError)
		return
	}
	cursor, hasCursor := parseChangeCursor(r)
	if !hasCursor {
		cursor, _ = store.LatestResourceCursor(r.Context())
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = fmt.Fprintf(w, "event: ready\ndata: {\"cursor\":%d}\n\n", cursor)
	flusher.Flush()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			changes, err := store.ResourceChangesAfter(r.Context(), cursor, 200)
			if err != nil || len(changes) == 0 {
				continue
			}
			cursor = changes[len(changes)-1].Seq
			seen := map[string]bool{}
			resources := make([]resourceInvalidation, 0, len(changes))
			for _, change := range changes {
				key := change.Resource + "|" + change.ResourceID
				if seen[key] {
					continue
				}
				seen[key] = true
				resources = append(resources, resourceInvalidation{Resource: change.Resource, ResourceID: change.ResourceID})
			}
			payload, _ := json.Marshal(map[string]any{"cursor": cursor, "resources": resources})
			_, _ = fmt.Fprintf(w, "id: %d\nevent: invalidate\ndata: %s\n\n", cursor, payload)
			flusher.Flush()
		}
	}
}
