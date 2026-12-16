package api

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"

	"github.com/biaobiaobiao108/gogoclaw/pkg/fileutil"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/messageutil"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func (h *Handler) readLegacySession(path string) (sessionFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return sessionFile{}, err
	}

	var sess sessionFile
	if err := json.Unmarshal(data, &sess); err != nil {
		return sessionFile{}, err
	}
	return sess, nil
}

func (h *Handler) readSessionMeta(path, sessionKey string) (memory.SessionMeta, error) {
	data, err := fileutil.ReadFileShared(path, maxSessionMetaFileBytes)
	if os.IsNotExist(err) {
		return memory.SessionMeta{Key: sessionKey}, nil
	}
	if err != nil {
		return memory.SessionMeta{}, err
	}

	var meta memory.SessionMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return memory.SessionMeta{}, err
	}
	if meta.Key == "" {
		meta.Key = sessionKey
	}
	return meta, nil
}

func (h *Handler) readSessionMessages(path string, skip int) ([]providers.Message, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	msgs := make([]providers.Message, 0)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxSessionJSONLLineSize)

	seen := 0
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		seen++
		if seen <= skip {
			continue
		}

		var msg providers.Message
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		if messageutil.IsTransientAssistantThoughtMessage(msg) {
			continue
		}
		msgs = append(msgs, msg)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return msgs, nil
}

func (h *Handler) readSessionMessagesPage(
	path string,
	skip, limit, beforeLine int,
) (sessionMessagesPage, error) {
	f, err := os.Open(path)
	if err != nil {
		return sessionMessagesPage{}, err
	}
	defer f.Close()

	type lineMessage struct {
		line    int
		message providers.Message
	}
	if limit > 200 {
		limit = 200
	}
	records := make([]lineMessage, 0)
	next := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxSessionJSONLLineSize)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		if beforeLine > 0 && lineNumber >= beforeLine {
			break
		}
		if lineNumber <= skip {
			continue
		}
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var msg providers.Message
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		if messageutil.IsTransientAssistantThoughtMessage(msg) {
			continue
		}
		record := lineMessage{line: lineNumber, message: msg}
		if limit > 0 && len(records) == limit+1 {
			records[next] = record
			next = (next + 1) % len(records)
		} else {
			records = append(records, record)
		}
	}
	if err := scanner.Err(); err != nil {
		return sessionMessagesPage{}, err
	}
	if next > 0 {
		records = append(append(make([]lineMessage, 0, len(records)), records[next:]...), records[:next]...)
	}

	if limit <= 0 {
		messages := make([]providers.Message, 0, len(records))
		for _, record := range records {
			messages = append(messages, record.message)
		}
		return sessionMessagesPage{Messages: messages}, nil
	}
	start := len(records) - limit
	if start < 0 {
		start = 0
	}
	page := sessionMessagesPage{
		Messages: make([]providers.Message, 0, len(records)-start),
		HasMore:  start > 0,
	}
	for _, record := range records[start:] {
		page.Messages = append(page.Messages, record.message)
	}
	if start > 0 {
		page.NextCursor = strconv.Itoa(records[start].line)
	}
	return page, nil
}

func (h *Handler) readJSONLSessionInfo(ctx context.Context, dir, sessionKey string) (sessionFile, string, error) {
	if sess, found, err := h.readSQLiteSessionInfo(ctx, dir, sessionKey); err != nil {
		return sessionFile{}, "", err
	} else if found {
		return sess, "", nil
	}
	base := filepath.Join(dir, sanitizeSessionKey(sessionKey))
	jsonlPath := base + ".jsonl"
	metaPath := base + ".meta.json"
	if _, err := os.Stat(jsonlPath); err != nil {
		return sessionFile{}, "", err
	}

	meta, err := h.readSessionMeta(metaPath, sessionKey)
	if err != nil {
		return sessionFile{}, "", err
	}

	updated := meta.UpdatedAt
	created := meta.CreatedAt
	if created.IsZero() || updated.IsZero() {
		if info, statErr := os.Stat(jsonlPath); statErr == nil {
			if created.IsZero() {
				created = info.ModTime()
			}
			if updated.IsZero() {
				updated = info.ModTime()
			}
		}
	}

	return sessionFile{
		Key:         meta.Key,
		Summary:     meta.Summary,
		Created:     created,
		Updated:     updated,
		Turn:        decodeTurnCheckpoint(meta.Turn),
		TurnHistory: decodeTurnCheckpointHistory(meta.TurnHistory),
	}, jsonlPath, nil
}

func (h *Handler) readJSONLSession(ctx context.Context, dir, sessionKey string) (sessionFile, error) {
	if sess, found, err := h.readSQLiteSession(ctx, dir, sessionKey); err != nil {
		return sessionFile{}, err
	} else if found {
		return sess, nil
	}
	sess, jsonlPath, err := h.readJSONLSessionInfo(ctx, dir, sessionKey)
	if err != nil {
		return sessionFile{}, err
	}
	messages, err := h.readSessionMessages(jsonlPath, 0)
	if err != nil {
		return sessionFile{}, err
	}
	sess.Messages = messages
	return sess, nil
}

func decodeTurnCheckpoint(raw json.RawMessage) session.TurnCheckpoint {
	var checkpoint session.TurnCheckpoint
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &checkpoint)
	}
	return checkpoint
}

func decodeTurnCheckpointHistory(raw []json.RawMessage) []session.TurnCheckpoint {
	if len(raw) == 0 {
		return nil
	}
	items := make([]session.TurnCheckpoint, 0, len(raw))
	for _, item := range raw {
		checkpoint := decodeTurnCheckpoint(item)
		if checkpoint.TurnID != "" {
			items = append(items, checkpoint)
		}
	}
	return items
}
