package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/messageutil"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
	"github.com/biaobiaobiao108/gogoclaw/pkg/utils"
)

// registerSessionRoutes binds session list and detail endpoints to the ServeMux.
func (h *Handler) registerSessionRoutes(mux *http.ServeMux) {
	h.registerConversationControlRoutes(mux)
	mux.HandleFunc("GET /api/sessions", h.handleListSessions)
	mux.HandleFunc("GET /api/sessions/search", h.handleSearchSessions)
	mux.HandleFunc("GET /api/sessions/{id}/branches", h.handleListBranches)
	mux.HandleFunc("PATCH /api/sessions/{id}", h.handlePatchSession)
	mux.HandleFunc("PUT /api/sessions/{id}/feedback/{message_id}", h.handleSetSessionFeedback)
	mux.HandleFunc("GET /api/sessions/{id}", h.handleGetSession)
	mux.HandleFunc("DELETE /api/sessions/{id}", h.handleDeleteSession)
	mux.HandleFunc("GET /api/uploads/config", h.handleUploadConfig)
	mux.HandleFunc("POST /api/uploads", h.handleUpload)
	mux.HandleFunc("DELETE /api/uploads", h.handleDeleteUpload)
	mux.HandleFunc("GET /api/attachments/{session_id}/{name}", h.handleAttachment)
}

// sessionFile mirrors the on-disk session JSON structure from pkg/session.
type sessionFile struct {
	Key         string                   `json:"key"`
	Messages    []providers.Message      `json:"messages"`
	Summary     string                   `json:"summary,omitempty"`
	Created     time.Time                `json:"created"`
	Updated     time.Time                `json:"updated"`
	Turn        session.TurnCheckpoint   `json:"turn,omitempty"`
	TurnHistory []session.TurnCheckpoint `json:"turn_history,omitempty"`
}

// sessionListItem is a lightweight summary returned by GET /api/sessions.
type sessionListItem struct {
	ID           string `json:"id"`
	BotID        string `json:"bot_id,omitempty"`
	Title        string `json:"title"`
	Preview      string `json:"preview"`
	MessageCount int    `json:"message_count"`
	Created      string `json:"created"`
	Updated      string `json:"updated"`
	Pinned       bool   `json:"pinned,omitempty"`
	Archived     bool   `json:"archived,omitempty"`
	ProjectID    string `json:"project_id,omitempty"`
	ProjectName  string `json:"project_name,omitempty"`
	updatedAt    time.Time
}

type sessionListResponse struct {
	Items      []sessionListItem `json:"items"`
	NextCursor string            `json:"next_cursor,omitempty"`
	HasMore    bool              `json:"has_more"`
}

type sessionListCursor struct {
	Pinned  bool   `json:"pinned"`
	Updated string `json:"updated"`
	ID      string `json:"id"`
}

type cachedSessionListPage struct {
	response sessionListResponse
	stamp    string
}

type cachedSessionRefs struct {
	stamp      string
	jsonlRefs  []picoJSONLSessionRef
	legacyRefs []picoLegacySessionRef
}

type sessionChatMessage struct {
	ID             string                     `json:"message_id,omitempty"`
	TurnID         string                     `json:"turn_id,omitempty"`
	Role           string                     `json:"role"`
	Author         string                     `json:"author,omitempty"`
	AuthorType     string                     `json:"author_type,omitempty"`
	AuthorID       string                     `json:"author_id,omitempty"`
	DeliveryScope  string                     `json:"delivery_scope,omitempty"`
	Content        string                     `json:"content"`
	Kind           string                     `json:"kind,omitempty"`
	ModelName      string                     `json:"model_name,omitempty"`
	CreatedAt      *time.Time                 `json:"created_at,omitempty"`
	Media          []string                   `json:"media,omitempty"`
	Attachments    []sessionChatAttachment    `json:"attachments,omitempty"`
	ToolCalls      []utils.VisibleToolCall    `json:"tool_calls,omitempty"`
	Sources        []sessionChatSource        `json:"sources,omitempty"`
	ProjectSources []sessionChatProjectSource `json:"project_sources,omitempty"`
}

type sessionMessagesPage struct {
	Messages   []providers.Message
	NextCursor string
	HasMore    bool
}

type sessionChatAttachment struct {
	ID          string `json:"id,omitempty"`
	Type        string `json:"type,omitempty"`
	URL         string `json:"url,omitempty"`
	Filename    string `json:"filename,omitempty"`
	ContentType string `json:"content_type,omitempty"`
}

// legacyPicoSessionPrefix is the legacy key prefix used by older Pico JSON/JSONL
// sessions before structured scope metadata existed.
const (
	legacyPicoSessionPrefix = "agent:main:pico:direct:pico:"
	picoSessionPrefix       = legacyPicoSessionPrefix

	// Upper bound for legacy JSONL compatibility reads. SQLite sessions do not
	// use line scanning and are not subject to this limit.
	maxSessionJSONLLineSize = 64 * 1024 * 1024
	maxSessionPreviewRunes  = 60

	handledToolResponseSummaryText = messageutil.HandledToolResponseSummary
)

func defaultToolFeedbackMaxArgsLength() int {
	defaults := config.AgentDefaults{}
	return defaults.GetToolFeedbackMaxArgsLength()
}

// extractLegacyPicoSessionID extracts the session UUID from an old Pico key.
// Returns the UUID and true if the key matches the Pico session pattern.
func extractLegacyPicoSessionID(key string) (string, bool) {
	if strings.HasPrefix(key, legacyPicoSessionPrefix) {
		return strings.TrimPrefix(key, legacyPicoSessionPrefix), true
	}
	return "", false
}

func sanitizeSessionKey(key string) string {
	key = strings.ReplaceAll(key, ":", "_")
	key = strings.ReplaceAll(key, "/", "_")
	key = strings.ReplaceAll(key, "\\", "_")
	return key
}

func pageLegacySessionMessages(messages []providers.Message, limit, before int) sessionMessagesPage {
	end := len(messages)
	if before > 0 {
		end = min(end, before-1)
	}
	if limit <= 0 {
		return sessionMessagesPage{Messages: messages[:end]}
	}
	start := end - limit
	if start < 0 {
		start = 0
	}
	page := sessionMessagesPage{
		Messages: messages[start:end],
		HasMore:  start > 0,
	}
	if start > 0 {
		page.NextCursor = strconv.Itoa(start + 1)
	}
	return page
}
