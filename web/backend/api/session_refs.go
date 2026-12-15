package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

type picoJSONLSessionRef struct {
	ID      string
	Key     string
	Storage string
}

type picoLegacySessionRef struct {
	ID   string
	Path string
}

func extractPicoSessionIDFromScope(scope session.SessionScope) (string, bool) {
	if !strings.EqualFold(strings.TrimSpace(scope.Channel), "pico") {
		return "", false
	}

	candidates := []string{
		strings.TrimSpace(scope.Values["sender"]),
		strings.TrimSpace(scope.Values["chat"]),
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if idx := strings.Index(candidate, "pico:"); idx >= 0 {
			sessionID := strings.TrimSpace(candidate[idx+len("pico:"):])
			if sessionID != "" {
				return sessionID, true
			}
		}
	}
	return "", false
}

func sessionRefFromMeta(meta memory.SessionMeta) (picoJSONLSessionRef, bool) {
	if len(meta.Scope) == 0 {
		if sessionID, ok := extractLegacyPicoSessionID(meta.Key); ok {
			return picoJSONLSessionRef{ID: sessionID, Key: meta.Key}, true
		}
		for _, alias := range meta.Aliases {
			if sessionID, ok := extractLegacyPicoSessionID(alias); ok {
				return picoJSONLSessionRef{ID: sessionID, Key: meta.Key}, true
			}
		}
		return picoJSONLSessionRef{}, false
	}
	var scope session.SessionScope
	if err := json.Unmarshal(meta.Scope, &scope); err != nil {
		return picoJSONLSessionRef{}, false
	}
	sessionID, ok := extractPicoSessionIDFromScope(scope)
	if !ok {
		if legacySessionID, ok := extractLegacyPicoSessionID(meta.Key); ok {
			return picoJSONLSessionRef{ID: legacySessionID, Key: meta.Key}, true
		}
		for _, alias := range meta.Aliases {
			if legacySessionID, ok := extractLegacyPicoSessionID(alias); ok {
				return picoJSONLSessionRef{ID: legacySessionID, Key: meta.Key}, true
			}
		}
		return picoJSONLSessionRef{}, false
	}
	return picoJSONLSessionRef{ID: sessionID, Key: meta.Key}, true
}

func sessionDirectoryStamp(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	hasher := fnv.New64a()
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		fmt.Fprintf(hasher, "%s\x00%d\x00%d\x00", entry.Name(), info.Size(), info.ModTime().UnixNano())
	}
	return strconv.FormatUint(hasher.Sum64(), 16), nil
}

func (h *Handler) findPicoJSONLSessions(dir string) ([]picoJSONLSessionRef, error) {
	cached, err := h.loadSessionRefs(dir)
	if err != nil {
		return nil, err
	}
	return append([]picoJSONLSessionRef(nil), cached.jsonlRefs...), nil
}

func (h *Handler) scanPicoJSONLSessions(dir string) ([]picoJSONLSessionRef, error) {
	sqliteRefs, err := h.scanSQLiteSessionRefs(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	refs := append([]picoJSONLSessionRef(nil), sqliteRefs...)
	seen := make(map[string]struct{}, len(refs))
	for _, ref := range refs {
		seen[ref.ID] = struct{}{}
	}
	metaBackedBases := make(map[string]struct{})
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".meta.json") {
			continue
		}
		name := entry.Name()
		metaPath := filepath.Join(dir, name)
		meta, err := h.readSessionMeta(metaPath, "")
		if err != nil {
			continue
		}
		ref, ok := sessionRefFromMeta(meta)
		if !ok || ref.Key == "" || ref.ID == "" {
			continue
		}
		metaBackedBases[strings.TrimSuffix(name, ".meta.json")] = struct{}{}
		if _, exists := seen[ref.ID]; exists {
			continue
		}
		seen[ref.ID] = struct{}{}
		refs = append(refs, ref)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		name := entry.Name()
		base := strings.TrimSuffix(name, ".jsonl")
		if _, ok := metaBackedBases[base]; ok {
			continue
		}
		ref, ok := jsonlSessionRefFromFilename(name)
		if !ok || ref.Key == "" || ref.ID == "" {
			continue
		}
		if _, exists := seen[ref.ID]; exists {
			continue
		}
		seen[ref.ID] = struct{}{}
		refs = append(refs, ref)
	}
	return refs, nil
}

func (h *Handler) findPicoJSONLSession(dir, sessionID string) (picoJSONLSessionRef, error) {
	if ref, found, err := h.findDirectSQLitePicoSession(dir, sessionID); err != nil {
		return picoJSONLSessionRef{}, err
	} else if found {
		return ref, nil
	}

	refs, err := h.findPicoJSONLSessions(dir)
	if err != nil {
		return picoJSONLSessionRef{}, err
	}
	for _, ref := range refs {
		if ref.ID == sessionID {
			return ref, nil
		}
	}
	return picoJSONLSessionRef{}, os.ErrNotExist
}

// findReadableSession accepts either a browser-facing Pico session ID or an
// explicit session key. Channel and isolated work sessions use their durable
// keys directly, so the inbox and chat viewer can open them without creating a
// second browser-only identifier.
func (h *Handler) findReadableSession(dir, sessionID string) (picoJSONLSessionRef, error) {
	if session.IsExplicitSessionKey(sessionID) {
		store, err := memory.OpenSQLiteStoreReadOnly(dir)
		if errors.Is(err, os.ErrNotExist) {
			return picoJSONLSessionRef{}, err
		}
		if err != nil {
			return picoJSONLSessionRef{}, err
		}
		defer store.Close()
		exists, err := store.SessionExists(context.Background(), sessionID)
		if err != nil {
			return picoJSONLSessionRef{}, err
		}
		if !exists {
			return picoJSONLSessionRef{}, os.ErrNotExist
		}
		meta, err := store.GetSessionMeta(context.Background(), sessionID)
		if err != nil {
			return picoJSONLSessionRef{}, err
		}
		if meta.Count <= meta.Skip && strings.TrimSpace(meta.Summary) == "" {
			return picoJSONLSessionRef{}, os.ErrNotExist
		}
		return picoJSONLSessionRef{ID: sessionID, Key: sessionID, Storage: "sqlite"}, nil
	}
	return h.findPicoJSONLSession(dir, sessionID)
}

func (h *Handler) findDirectSQLitePicoSession(dir, sessionID string) (picoJSONLSessionRef, bool, error) {
	if strings.TrimSpace(sessionID) == "" {
		return picoJSONLSessionRef{}, false, nil
	}
	store, err := memory.OpenSQLiteStoreReadOnly(dir)
	if errors.Is(err, os.ErrNotExist) {
		return picoJSONLSessionRef{}, false, nil
	}
	if err != nil {
		return picoJSONLSessionRef{}, false, err
	}
	defer store.Close()

	metas, err := store.ListPicoSessionRefCandidates(context.Background(), legacyPicoSessionPrefix, sessionID)
	if err != nil {
		return picoJSONLSessionRef{}, false, err
	}
	for _, meta := range metas {
		ref, ok := sessionRefFromMeta(meta)
		if !ok || ref.ID != sessionID {
			continue
		}
		ref.Storage = "sqlite"
		return ref, true, nil
	}
	return picoJSONLSessionRef{}, false, nil
}

func (h *Handler) findLegacyPicoSessions(dir string) ([]picoLegacySessionRef, error) {
	cached, err := h.loadSessionRefs(dir)
	if err != nil {
		return nil, err
	}
	return append([]picoLegacySessionRef(nil), cached.legacyRefs...), nil
}

func (h *Handler) loadSessionRefs(dir string) (cachedSessionRefs, error) {
	stamp, err := sessionDirectoryStamp(dir)
	if err != nil {
		return cachedSessionRefs{}, err
	}
	key := filepath.Clean(dir)
	h.sessionListMu.Lock()
	cached, ok := h.sessionRefCache[key]
	h.sessionListMu.Unlock()
	if ok && cached.stamp == stamp {
		return cached, nil
	}

	jsonlRefs, err := h.scanPicoJSONLSessions(dir)
	if err != nil {
		return cachedSessionRefs{}, err
	}
	legacyRefs, err := h.scanLegacyPicoSessions(dir)
	if err != nil {
		return cachedSessionRefs{}, err
	}
	entry := cachedSessionRefs{
		stamp:      stamp,
		jsonlRefs:  append([]picoJSONLSessionRef(nil), jsonlRefs...),
		legacyRefs: append([]picoLegacySessionRef(nil), legacyRefs...),
	}
	h.sessionListMu.Lock()
	h.sessionRefCache[key] = entry
	h.sessionListMu.Unlock()
	return entry, nil
}

func (h *Handler) scanLegacyPicoSessions(dir string) ([]picoLegacySessionRef, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	refs := make([]picoLegacySessionRef, 0)
	seen := make(map[string]struct{})
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".json" || strings.HasSuffix(name, ".meta.json") {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		sess, err := h.readLegacySession(path)
		if err != nil || isEmptySession(sess) {
			continue
		}

		sessionID, ok := extractLegacyPicoSessionID(sess.Key)
		if !ok || sessionID == "" {
			continue
		}
		if _, exists := seen[sessionID]; exists {
			continue
		}
		seen[sessionID] = struct{}{}
		refs = append(refs, picoLegacySessionRef{ID: sessionID, Path: path})
	}
	return refs, nil
}

func jsonlSessionRefFromFilename(name string) (picoJSONLSessionRef, bool) {
	if !strings.HasSuffix(name, ".jsonl") {
		return picoJSONLSessionRef{}, false
	}
	base := strings.TrimSuffix(name, ".jsonl")
	if base == "" {
		return picoJSONLSessionRef{}, false
	}

	legacyPrefix := sanitizeSessionKey(legacyPicoSessionPrefix)
	if strings.HasPrefix(base, legacyPrefix) {
		sessionID := strings.TrimPrefix(base, legacyPrefix)
		if sessionID == "" {
			return picoJSONLSessionRef{}, false
		}
		return picoJSONLSessionRef{
			ID:  sessionID,
			Key: legacyPicoSessionPrefix + sessionID,
		}, true
	}

	if session.IsOpaqueSessionKey(base) {
		return picoJSONLSessionRef{
			ID:  base,
			Key: base,
		}, true
	}

	return picoJSONLSessionRef{}, false
}

func (h *Handler) findLegacyPicoSession(dir, sessionID string) (picoLegacySessionRef, error) {
	refs, err := h.findLegacyPicoSessions(dir)
	if err != nil {
		return picoLegacySessionRef{}, err
	}
	for _, ref := range refs {
		if ref.ID == sessionID {
			return ref, nil
		}
	}
	return picoLegacySessionRef{}, os.ErrNotExist
}

func (h *Handler) sessionsDir() (string, error) {
	// Keep config parsing off the session-list hot path while still reacting to
	// workspace changes written through the config file.
	stamp, ok := sessionFilesStamp(h.configPath)
	if ok {
		h.sessionsDirMu.Lock()
		if h.sessionsDirStamp == stamp && h.sessionsDirPath != "" {
			dir := h.sessionsDirPath
			h.sessionsDirMu.Unlock()
			return dir, nil
		}
		h.sessionsDirMu.Unlock()
	}

	cfg, err := config.LoadConfig(h.configPath)
	if err != nil {
		return "", err
	}

	dir := resolveSessionsDir(cfg.Agents.Defaults.Workspace)
	if ok {
		h.sessionsDirMu.Lock()
		h.sessionsDirStamp = stamp
		h.sessionsDirPath = dir
		h.sessionsDirMu.Unlock()
	}
	return dir, nil
}

func (h *Handler) sessionDirs() ([]string, error) {
	dir, err := h.sessionsDir()
	if err != nil {
		return nil, err
	}
	return []string{filepath.Clean(dir)}, nil
}

func (h *Handler) sessionDirForSession(sessionID string) (string, error) {
	dirs, err := h.sessionDirs()
	if err != nil {
		return "", err
	}
	for _, dir := range dirs {
		if h.sessionExists(dir, sessionID) {
			return dir, nil
		}
	}
	if len(dirs) == 0 {
		return "", fmt.Errorf("sessions directory is unavailable")
	}
	return dirs[0], nil
}

func (h *Handler) sessionRuntimeSettings() (string, int, error) {
	cfg, err := config.LoadConfig(h.configPath)
	if err != nil {
		return "", 0, err
	}

	return resolveSessionsDir(cfg.Agents.Defaults.Workspace), cfg.Agents.Defaults.GetToolFeedbackMaxArgsLength(), nil
}

func resolveSessionsDir(workspace string) string {
	return filepath.Join(resolveWorkspacePath(workspace), "sessions")
}

func resolveWorkspacePath(workspace string) string {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		home, _ := os.UserHomeDir()
		workspace = filepath.Join(home, ".gogoclaw", "workspace")
	}
	if workspace == "~" {
		home, _ := os.UserHomeDir()
		return home
	}
	if strings.HasPrefix(workspace, "~/") || strings.HasPrefix(workspace, `~\`) {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, workspace[2:])
	}
	return workspace
}
