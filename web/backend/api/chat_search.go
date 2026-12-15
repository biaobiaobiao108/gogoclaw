package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/biaobiaobiao108/gogoclaw/pkg/chatmeta"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func (h *Handler) handleSearchSessions(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeJSON(w, http.StatusOK, []sessionSearchResult{})
		return
	}
	limit := 30
	if value, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && value > 0 {
		limit = min(value, 100)
	}
	botFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("bot_id")))
	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions directory", http.StatusInternalServerError)
		return
	}
	store, err := memory.OpenSQLiteStoreReadOnly(dir)
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusOK, []sessionSearchResult{})
		return
	}
	if err == nil {
		defer store.Close()
		ctx := r.Context()
		archived := r.URL.Query().Get("archived")
		results, searchErr := searchSQLiteSessions(ctx, store, strings.ToLower(query), query, archived == "1" || archived == "true", botFilter, h.mainBotID(), limit)
		if ctx.Err() != nil {
			return
		}
		if searchErr == nil {
			writeJSON(w, http.StatusOK, results)
			return
		}
		err = searchErr
	}
	logger.Warnf("failed to search SQLite sessions: %v", err)
	http.Error(w, "failed to search sessions", http.StatusInternalServerError)
}

func searchSQLiteSessions(
	ctx context.Context, store *memory.SQLiteStore, normalizedQuery, query string, archived bool, agentID, defaultAgentID string, limit int,
) ([]sessionSearchResult, error) {
	picoResults, err := searchPicoSQLiteSessions(ctx, store, normalizedQuery, query, archived, agentID, defaultAgentID, limit)
	if err != nil {
		return nil, err
	}
	explicitResults, err := searchExplicitSQLiteSessions(ctx, store, normalizedQuery, query, archived, agentID, defaultAgentID, limit)
	if err != nil {
		return nil, err
	}
	results := append(picoResults, explicitResults...)
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Pinned != results[j].Pinned {
			return results[i].Pinned
		}
		left, leftErr := time.Parse(time.RFC3339Nano, results[i].Updated)
		right, rightErr := time.Parse(time.RFC3339Nano, results[j].Updated)
		if leftErr == nil && rightErr == nil && !left.Equal(right) {
			return left.After(right)
		}
		if results[i].Updated != results[j].Updated {
			return results[i].Updated > results[j].Updated
		}
		return results[i].ID > results[j].ID
	})
	seen := make(map[string]struct{}, len(results))
	unique := results[:0]
	for _, result := range results {
		if _, exists := seen[result.ID]; exists {
			continue
		}
		seen[result.ID] = struct{}{}
		unique = append(unique, result)
		if len(unique) == limit {
			break
		}
	}
	return unique, nil
}

func searchPicoSQLiteSessions(
	ctx context.Context, store *memory.SQLiteStore, normalizedQuery, query string, archived bool, agentID, defaultAgentID string, limit int,
) ([]sessionSearchResult, error) {
	results := make([]sessionSearchResult, 0, limit)
	for entry, err := range store.SearchPicoSessions(ctx, legacyPicoSessionPrefix, archived, normalizedQuery, agentID, defaultAgentID) {
		if err != nil {
			return nil, err
		}
		item, err := sqliteSessionListItem(entry.PicoSessionListEntry)
		if err != nil {
			return nil, err
		}
		if result, ok := searchSessionResultForItem(item, normalizedQuery); ok {
			results = append(results, result)
		} else if len(entry.Message) != 0 {
			var message providers.Message
			if err := json.Unmarshal(entry.Message, &message); err != nil {
				return nil, err
			}
			results = append(results, searchSessionMessageResult(item, message, query))
		}
		if len(results) == limit {
			break
		}
	}
	return results, nil
}

func searchExplicitSQLiteSessions(
	ctx context.Context, store *memory.SQLiteStore, normalizedQuery, query string, archived bool, agentID, defaultAgentID string, limit int,
) ([]sessionSearchResult, error) {
	metas, err := store.ListSessionMeta(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]sessionSearchResult, 0, limit)
	for _, meta := range metas {
		if len(meta.Scope) == 0 || (meta.Count <= meta.Skip && strings.TrimSpace(meta.Summary) == "") {
			continue
		}
		var scope session.SessionScope
		if json.Unmarshal(meta.Scope, &scope) != nil {
			continue
		}
		channel := strings.ToLower(strings.TrimSpace(scope.Channel))
		if channel == "" || channel == "pico" {
			continue
		}
		itemBotID := strings.ToLower(strings.TrimSpace(scope.AgentID))
		if itemBotID == "" {
			itemBotID = session.ResolveAgentID(nil, meta.Key)
		}
		if itemBotID == "" {
			itemBotID = strings.ToLower(strings.TrimSpace(defaultAgentID))
		}
		if itemBotID == "" {
			itemBotID = "main"
		}
		if agentID != "" && itemBotID != agentID {
			continue
		}
		ui, err := explicitSearchUIMeta(ctx, store, meta.Key)
		if err != nil {
			return nil, err
		}
		if ui.Archived != archived {
			continue
		}
		title := strings.TrimSpace(ui.Title)
		if title == "" || ui.TitleSource == "auto" {
			title = explicitSessionSearchTitle(scope)
		}
		item := sessionListItem{
			ID: meta.Key, BotID: itemBotID, Title: title, Preview: strings.TrimSpace(meta.Summary),
			MessageCount: max(meta.Count-meta.Skip, 0), Created: meta.CreatedAt.UTC().Format(time.RFC3339Nano),
			Updated: meta.UpdatedAt.UTC().Format(time.RFC3339Nano), Pinned: ui.Pinned, Archived: ui.Archived,
		}
		result, matched := searchSessionResultForItem(item, normalizedQuery)
		if !matched {
			match, found, matchErr := store.FindSessionMessage(ctx, meta.Key, normalizedQuery)
			if matchErr != nil {
				return nil, matchErr
			}
			if !found {
				continue
			}
			result = sessionSearchResultFromItem(item)
			result.MessageID = match.ID
			result.MessageRole = match.Role
			result.Snippet = searchSnippet(match.Content, query, 120)
			if result.Preview == "" {
				result.Preview = truncateRunes(match.Content, maxSessionPreviewRunes)
			}
		}
		project, projectErr := store.SessionChatProject(ctx, meta.Key)
		if projectErr != nil {
			return nil, projectErr
		}
		if project != nil {
			result.ProjectID = project.ID
			result.ProjectName = project.Name
		}
		results = append(results, result)
	}
	return results, nil
}

type explicitSearchUIState struct {
	Title       string `json:"title"`
	TitleSource string `json:"title_source"`
	Pinned      bool   `json:"pinned"`
	Archived    bool   `json:"archived"`
}

func explicitSearchUIMeta(ctx context.Context, store *memory.SQLiteStore, sessionKey string) (explicitSearchUIState, error) {
	raw, err := store.ChatUIMeta(ctx, sessionKey)
	if err != nil || len(raw) == 0 {
		return explicitSearchUIState{}, err
	}
	var state explicitSearchUIState
	if err := json.Unmarshal(raw, &state); err != nil {
		return explicitSearchUIState{}, err
	}
	return state, nil
}

func explicitSessionSearchTitle(scope session.SessionScope) string {
	if strings.EqualFold(strings.TrimSpace(scope.Channel), "delegation") {
		agentID := strings.TrimSpace(scope.AgentID)
		if agentID == "" {
			return "Internal work"
		}
		return "Internal work · " + agentID
	}
	return channelConversationTitle(scope)
}

func sessionSearchResultFromItem(item sessionListItem) sessionSearchResult {
	return sessionSearchResult{
		ID: item.ID, BotID: item.BotID, Title: item.Title, Preview: item.Preview, MessageCount: item.MessageCount,
		Created: item.Created, Updated: item.Updated, Pinned: item.Pinned, Archived: item.Archived,
		ProjectID: item.ProjectID, ProjectName: item.ProjectName,
	}
}

func searchSessionMessageResult(item sessionListItem, message providers.Message, query string) sessionSearchResult {
	result := sessionSearchResultFromItem(item)
	result.MessageID = message.ID
	result.MessageRole = message.Role
	result.Snippet = searchSnippet(message.Content, query, 120)
	return result
}

func searchSessionResultForItem(item sessionListItem, normalizedQuery string) (sessionSearchResult, bool) {
	if strings.Contains(strings.ToLower(item.Title), normalizedQuery) || strings.Contains(strings.ToLower(item.Preview), normalizedQuery) {
		base := sessionSearchResultFromItem(item)
		base.Snippet = item.Preview
		return base, true
	}
	return sessionSearchResult{}, false
}

func searchSnippet(content, query string, limit int) string {
	runes := []rune(strings.TrimSpace(content))
	if len(runes) <= limit {
		return string(runes)
	}
	normalizedContent := strings.ToLower(string(runes))
	normalizedQuery := strings.ToLower(strings.TrimSpace(query))
	byteIndex := strings.Index(normalizedContent, normalizedQuery)
	index := -1
	if byteIndex >= 0 {
		index = utf8.RuneCountInString(normalizedContent[:byteIndex])
	}
	if index < 0 {
		return string(runes[:limit]) + "…"
	}
	start := max(0, index-limit/3)
	end := min(len(runes), start+limit)
	if end-start < limit {
		start = max(0, end-limit)
	}
	prefix := ""
	suffix := ""
	if start > 0 {
		prefix = "…"
	}
	if end < len(runes) {
		suffix = "…"
	}
	return prefix + string(runes[start:end]) + suffix
}

var searchSourcePattern = regexp.MustCompile(`(?m)^\s*\d+\.\s+([^\n]+)\r?\n\s*(https?://[^\s]+)\s*$`)

func extractSessionSources(content string) []sessionChatSource {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	sources := make([]sessionChatSource, 0)
	for _, match := range searchSourcePattern.FindAllStringSubmatch(content, -1) {
		sources = append(sources, sessionChatSource{Title: strings.TrimSpace(match[1]), URL: strings.TrimRight(match[2], ".,;)")})
	}
	return dedupeSessionSources(sources)
}

func mergeSessionSources(groups ...[]sessionChatSource) []sessionChatSource {
	merged := make([]sessionChatSource, 0)
	for _, group := range groups {
		merged = append(merged, group...)
	}
	return dedupeSessionSources(merged)
}

func dedupeSessionSources(sources []sessionChatSource) []sessionChatSource {
	seen := make(map[string]struct{}, len(sources))
	out := make([]sessionChatSource, 0, len(sources))
	for _, source := range sources {
		source.URL = strings.TrimSpace(source.URL)
		parsed, err := url.Parse(source.URL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			continue
		}
		if _, exists := seen[source.URL]; exists {
			continue
		}
		seen[source.URL] = struct{}{}
		if strings.TrimSpace(source.Title) == "" {
			source.Title = parsed.Host
		}
		out = append(out, source)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

func (h *Handler) handleListBranches(w http.ResponseWriter, r *http.Request) {
	dir, err := h.sessionsDir()
	if err != nil {
		http.Error(w, "failed to resolve sessions directory", http.StatusInternalServerError)
		return
	}
	groups, err := h.readSessionBranches(dir, r.PathValue("id"))
	if err != nil {
		http.Error(w, "failed to read branches", http.StatusInternalServerError)
		return
	}
	if groups == nil {
		groups = []chatmeta.BranchGroup{}
	}
	writeJSON(w, http.StatusOK, groups)
}
