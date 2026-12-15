package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

// handleListSessions returns a list of Pico session summaries.
//
//	GET /api/sessions
func (h *Handler) handleListSessions(w http.ResponseWriter, r *http.Request) {
	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions directory", http.StatusInternalServerError)
		return
	}
	archivedOnly := r.URL.Query().Get("archived") == "1" || r.URL.Query().Get("archived") == "true"
	projectFilter := strings.TrimSpace(r.URL.Query().Get("project_id"))
	botFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("bot_id")))
	if projectFilter != "" && projectFilter != "none" && !validAttachmentSessionID(projectFilter) {
		http.Error(w, "invalid project filter", http.StatusBadRequest)
		return
	}
	unpaginated := r.URL.Query().Get("limit") == "" && r.URL.Query().Get("cursor") == ""
	limit := 30
	if val, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && val > 0 {
		limit = min(val, 100)
	}
	cursor, cursorErr := decodeSessionListCursor(r.URL.Query().Get("cursor"))
	if cursorErr != nil {
		http.Error(w, "invalid session cursor", http.StatusBadRequest)
		return
	}
	if unpaginated {
		limit = -1
	}
	response, err := h.readSQLiteSessionListPage(r.Context(), dir, archivedOnly, projectFilter, botFilter, h.mainBotID(), cursor, limit)
	if err != nil {
		logger.Warnf("failed to page sessions: %v", err)
		http.Error(w, "failed to read sessions", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if unpaginated {
		json.NewEncoder(w).Encode(response.Items)
		return
	}
	json.NewEncoder(w).Encode(response)
}

func encodeSessionListCursor(item sessionListItem) string {
	data, err := json.Marshal(sessionListCursor{
		Pinned:  item.Pinned,
		Updated: item.updatedAt.UTC().Format(time.RFC3339Nano),
		ID:      item.ID,
	})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeSessionListCursor(raw string) (*sessionListCursor, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, err
	}
	var cursor sessionListCursor
	if err := json.Unmarshal(data, &cursor); err != nil {
		return nil, err
	}
	if cursor.Updated == "" || cursor.ID == "" {
		return nil, fmt.Errorf("incomplete cursor")
	}
	if _, err := time.Parse(time.RFC3339Nano, cursor.Updated); err != nil {
		if _, fallbackErr := time.Parse(time.RFC3339, cursor.Updated); fallbackErr != nil {
			return nil, err
		}
	}
	return &cursor, nil
}

// handleGetSession returns the full message history for a specific session.
//
//	GET /api/sessions/{id}
func (h *Handler) handleGetSession(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("id")
	if sessionID == "" {
		http.Error(w, "missing session id", http.StatusBadRequest)
		return
	}

	dir, toolFeedbackMaxArgsLength, err := h.sessionRuntimeSettings()
	if err != nil {
		http.Error(w, "failed to resolve sessions directory", http.StatusInternalServerError)
		return
	}

	limit := 80
	if value, parseErr := strconv.Atoi(r.URL.Query().Get("limit")); parseErr == nil && value > 0 {
		limit = value
	}
	if limit > 200 {
		limit = 200
	}
	beforeLine := 0
	if rawCursor := strings.TrimSpace(r.URL.Query().Get("cursor")); rawCursor != "" {
		value, parseErr := strconv.Atoi(rawCursor)
		if parseErr != nil || value <= 0 {
			http.Error(w, "invalid message cursor", http.StatusBadRequest)
			return
		}
		beforeLine = value
	}

	ref, refErr := h.findReadableSession(dir, sessionID)
	var sess sessionFile
	var page sessionMessagesPage
	err = refErr
	if refErr == nil {
		sess, _, err = h.readJSONLSessionInfo(dir, ref.Key)
		if err == nil {
			if ref.Storage == "sqlite" {
				page, err = h.readSQLiteSessionPage(dir, ref.Key, limit, int64(beforeLine))
			} else {
				base := filepath.Join(dir, sanitizeSessionKey(ref.Key))
				page, err = h.readSessionMessagesPage(base+".jsonl", 0, limit, beforeLine)
			}
			sess.Messages = page.Messages
		}
	}
	if err == nil && isEmptySession(sess) {
		err = os.ErrNotExist
	}
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if legacyRef, legacyErr := h.findLegacyPicoSession(dir, sessionID); legacyErr == nil {
				sess, err = h.readLegacySession(legacyRef.Path)
				if err == nil {
					page = pageLegacySessionMessages(sess.Messages, limit, beforeLine)
					sess.Messages = page.Messages
				}
			}
			if err == nil && isEmptySession(sess) {
				err = os.ErrNotExist
			}
		}
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				http.Error(w, "session not found", http.StatusNotFound)
			} else {
				http.Error(w, "failed to parse session", http.StatusInternalServerError)
			}
			return
		}
	}

	for i := range sess.Messages {
		if sess.Messages[i].CreatedAt == nil {
			sess.Messages[i].CreatedAt = &sess.Updated
		}
	}
	messages := detailSessionMessages(sessionID, sess.Messages, toolFeedbackMaxArgsLength)
	projectSources := h.loadSessionProjectSources(r.Context(), dir, sessionID, messages)
	applyProjectSourcesToMessages(messages, projectSources)
	uiMeta := h.readChatUIMeta(dir)
	item := buildSessionListItem(sessionID, sess, toolFeedbackMaxArgsLength)
	applySessionMeta(&item, uiMeta.Sessions[sessionID])
	projectID, projectName, agentID, channelName := "", "", "", ""
	if store, openErr := memory.OpenSQLiteStoreReadOnly(dir); openErr == nil {
		if project, projectErr := store.SessionChatProject(r.Context(), sessionID); projectErr == nil && project != nil {
			projectID, projectName = project.ID, project.Name
		}
		if meta, metaErr := store.GetSessionMeta(r.Context(), ref.Key); metaErr == nil && len(meta.Scope) > 0 {
			var scope session.SessionScope
			if json.Unmarshal(meta.Scope, &scope) == nil {
				agentID = scope.AgentID
				channelName = scope.Channel
			}
		}
		_ = store.Close()
	}
	sessionKey := ref.Key
	if sessionKey == "" {
		sessionKey = sess.Key
	}
	if strings.TrimSpace(agentID) == "" {
		agentID = session.ResolveAgentID(nil, sessionKey)
	}
	if strings.TrimSpace(agentID) == "" {
		agentID = h.mainBotID()
	}
	agentID = strings.ToLower(strings.TrimSpace(agentID))
	item.BotID = agentID
	branches, branchErr := h.readSessionBranches(dir, sessionID)
	if branchErr != nil {
		logger.Warnf("failed to read chat branches for session %s: %v", sessionID, branchErr)
		branches = nil
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":                sessionID,
		"session_key":       sessionKey,
		"title":             item.Title,
		"messages":          messages,
		"next_cursor":       page.NextCursor,
		"has_more":          page.HasMore,
		"summary":           sess.Summary,
		"created":           sess.Created.Format(time.RFC3339),
		"updated":           sess.Updated.Format(time.RFC3339),
		"turn":              sess.Turn,
		"turn_history":      sess.TurnHistory,
		"feedback":          uiMeta.Sessions[sessionID].Feedback,
		"branches":          publicBranchGroups(branches),
		"project_id":        projectID,
		"project_name":      projectName,
		"agent_id":          agentID,
		"channel":           channelName,
		"conversation_kind": conversationKindForChannel(channelName),
	})
}

func conversationKindForChannel(channel string) string {
	channel = strings.ToLower(strings.TrimSpace(channel))
	switch {
	case channel == "pico":
		return "web"
	case isExternalSessionScope(session.SessionScope{Channel: channel}):
		return "channel"
	case channel != "":
		return "work"
	default:
		return "web"
	}
}

func (h *Handler) loadSessionProjectSources(ctx context.Context, dir, sessionID string, messages []sessionChatMessage) map[string][]sessionChatProjectSource {
	turnIDs := make([]string, 0)
	seen := make(map[string]struct{})
	for _, message := range messages {
		turnID := strings.TrimSpace(message.TurnID)
		if turnID == "" || message.Role != "assistant" {
			continue
		}
		if _, ok := seen[turnID]; ok {
			continue
		}
		seen[turnID] = struct{}{}
		turnIDs = append(turnIDs, turnID)
	}
	if len(turnIDs) == 0 {
		return nil
	}
	store, err := memory.OpenSQLiteStoreReadOnly(dir)
	if err != nil {
		return nil
	}
	defer store.Close()
	stored, err := store.ChatProjectTurnSources(ctx, sessionID, turnIDs)
	if err != nil {
		return nil
	}
	result := make(map[string][]sessionChatProjectSource, len(stored))
	for turnID, sources := range stored {
		for _, source := range sources {
			contentURL := ""
			if source.ContentAvailable {
				contentURL = projectFileContentURL(source.ProjectID, source.FileID)
			}
			result[turnID] = append(result[turnID], sessionChatProjectSource{
				ProjectID: source.ProjectID, FileID: source.FileID, Filename: source.Filename,
				Locator: source.Locator, Snippet: source.Snippet,
				ContentURL: contentURL,
			})
		}
	}
	return result
}

func applyProjectSourcesToMessages(messages []sessionChatMessage, sources map[string][]sessionChatProjectSource) {
	if len(sources) == 0 {
		return
	}
	lastAssistant := make(map[string]int)
	for i, message := range messages {
		if message.Role == "assistant" && strings.TrimSpace(message.TurnID) != "" {
			lastAssistant[message.TurnID] = i
		}
	}
	for turnID, index := range lastAssistant {
		messages[index].ProjectSources = append([]sessionChatProjectSource(nil), sources[turnID]...)
	}
}

func sessionTurnMayBeActive(status string) bool {
	switch status {
	case "running", "awaiting_approval", "resuming":
		return true
	default:
		return false
	}
}

// handleDeleteSession deletes a specific session.
//
//	DELETE /api/sessions/{id}
func (h *Handler) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("id")
	if sessionID == "" {
		http.Error(w, "missing session id", http.StatusBadRequest)
		return
	}

	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions directory", http.StatusInternalServerError)
		return
	}

	removed := false
	ref, err := h.findPicoJSONLSession(dir, sessionID)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Warnf("failed to find session %s: %v", sessionID, err)
		http.Error(w, "failed to find session", http.StatusInternalServerError)
		return
	}
	refFound := err == nil
	legacyRef, err := h.findLegacyPicoSession(dir, sessionID)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Warnf("failed to find legacy session %s: %v", sessionID, err)
		http.Error(w, "failed to find session", http.StatusInternalServerError)
		return
	}
	legacyFound := err == nil
	if refFound {
		base := filepath.Join(dir, sanitizeSessionKey(ref.Key))
		if sess, _, err := h.readJSONLSessionInfo(dir, ref.Key); err != nil {
			http.Error(w, "failed to read session", http.StatusInternalServerError)
			return
		} else if sessionTurnMayBeActive(sess.Turn.Status) && h.gatewayAvailableForProxy() {
			http.Error(w, "stop the active task before deleting this session", http.StatusConflict)
			return
		}
		if ref.Storage == "sqlite" {
			store, openErr := memory.OpenSQLiteStore(dir)
			if openErr != nil {
				http.Error(w, "failed to open session store", http.StatusInternalServerError)
				return
			}
			removed, openErr = store.DeletePicoSession(r.Context(), ref.Key, sessionID, h.gatewayAvailableForProxy())
			closeErr := store.Close()
			if errors.Is(openErr, memory.ErrPicoInboundInFlight) {
				http.Error(w, "stop the gateway before deleting a session with an in-flight request", http.StatusConflict)
				return
			}
			if openErr != nil || closeErr != nil {
				http.Error(w, "failed to delete session", http.StatusInternalServerError)
				return
			}
		} else {
			if err := clearSessionSQLite(r, dir, ref.Key, sessionID, h.gatewayAvailableForProxy()); err != nil {
				writeSessionCleanupError(w, err)
				return
			}
			for _, path := range []string{base + ".jsonl", base + ".meta.json"} {
				if err := os.Remove(path); err != nil {
					if os.IsNotExist(err) {
						continue
					}
					http.Error(w, "failed to delete session", http.StatusInternalServerError)
					return
				}
				removed = true
			}
		}
	}

	if legacyFound {
		legacy, err := h.readLegacySession(legacyRef.Path)
		if err != nil {
			http.Error(w, "failed to read session", http.StatusInternalServerError)
			return
		}
		if sessionTurnMayBeActive(legacy.Turn.Status) && h.gatewayAvailableForProxy() {
			http.Error(w, "stop the active task before deleting this session", http.StatusConflict)
			return
		}
		if err := clearSessionSQLite(r, dir, legacy.Key, sessionID, h.gatewayAvailableForProxy()); err != nil {
			writeSessionCleanupError(w, err)
			return
		}
		if err := os.Remove(legacyRef.Path); err != nil {
			if !os.IsNotExist(err) {
				http.Error(w, "failed to delete session", http.StatusInternalServerError)
				return
			}
		} else {
			removed = true
		}
	}

	if !removed {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	if cleanupErr := h.cleanupDeletedSessionData(dir, sessionID); cleanupErr != nil {
		logger.Warnf("failed to clean chat data for deleted session %s: %v", sessionID, cleanupErr)
		http.Error(w, "session deleted but failed to clean associated data", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
