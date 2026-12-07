package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
)

const maxCachedSessionPages = 64

func sessionFilesStamp(paths ...string) (string, bool) {
	var builder strings.Builder
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			if strings.HasSuffix(path, "-wal") && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", false
		}
		fmt.Fprintf(&builder, "%s:%d:%d;", path, info.Size(), info.ModTime().UnixNano())
	}
	return builder.String(), true
}

func (h *Handler) cachedSessionListPage(key string, paths ...string) (sessionListResponse, bool) {
	stamp, ok := sessionFilesStamp(paths...)
	if !ok {
		return sessionListResponse{}, false
	}
	h.sessionListMu.Lock()
	defer h.sessionListMu.Unlock()
	entry, ok := h.sessionPageCache[key]
	if !ok || entry.stamp != stamp {
		delete(h.sessionPageCache, key)
		return sessionListResponse{}, false
	}
	return cloneSessionListPage(entry.response), true
}

func (h *Handler) storeCachedSessionListPage(key string, response sessionListResponse, paths ...string) {
	stamp, ok := sessionFilesStamp(paths...)
	if !ok {
		return
	}
	h.sessionListMu.Lock()
	defer h.sessionListMu.Unlock()
	if h.sessionPageCache == nil {
		h.sessionPageCache = make(map[string]cachedSessionListPage)
	}
	if len(h.sessionPageCache) >= maxCachedSessionPages {
		for cachedKey := range h.sessionPageCache {
			delete(h.sessionPageCache, cachedKey)
			break
		}
	}
	h.sessionPageCache[key] = cachedSessionListPage{
		response: cloneSessionListPage(response),
		stamp:    stamp,
	}
}

func cloneSessionListPage(response sessionListResponse) sessionListResponse {
	response.Items = append([]sessionListItem(nil), response.Items...)
	return response
}

func (h *Handler) pruneSessionPageCache(dir string) {
	h.sessionListMu.Lock()
	defer h.sessionListMu.Unlock()
	for key := range h.sessionPageCache {
		if strings.HasPrefix(key, "sqlite-page:"+filepath.Clean(dir)+":") {
			delete(h.sessionPageCache, key)
		}
	}
}

func clearSessionSQLite(r *http.Request, dir, key, picoID string, gatewayRunning bool) error {
	store, err := memory.OpenSQLiteStore(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, clearErr := store.DeletePicoSession(r.Context(), key, picoID, gatewayRunning)
	return errors.Join(clearErr, store.Close())
}

func writeSessionCleanupError(w http.ResponseWriter, err error) {
	if errors.Is(err, memory.ErrPicoInboundInFlight) {
		http.Error(w, "stop the gateway before deleting a session with an in-flight request", http.StatusConflict)
		return
	}
	http.Error(w, "failed to delete session context", http.StatusInternalServerError)
}
