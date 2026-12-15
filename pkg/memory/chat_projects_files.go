package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *SQLiteStore) CreateChatProjectFile(ctx context.Context, file ChatProjectFile) (ChatProjectFile, error) {
	if strings.TrimSpace(file.ProjectID) == "" || strings.TrimSpace(file.ID) == "" || strings.TrimSpace(file.OriginalName) == "" {
		return ChatProjectFile{}, fmt.Errorf("project file metadata is incomplete")
	}
	if file.Status == "" {
		file.Status = "processing"
	}
	now := time.Now()
	if file.CreatedAt.IsZero() {
		file.CreatedAt = now
	}
	ctx = sqliteContext(ctx)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ChatProjectFile{}, err
	}
	defer tx.Rollback()
	var count int
	var total int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(size_bytes), 0)
		FROM chat_project_files WHERE project_id = ?`, file.ProjectID).Scan(&count, &total); err != nil {
		return ChatProjectFile{}, fmt.Errorf("memory: inspect project file quota: %w", err)
	}
	if count >= ChatProjectMaxFiles {
		return ChatProjectFile{}, ErrChatProjectFileCount
	}
	if file.SizeBytes > ChatProjectMaxBytes-total {
		return ChatProjectFile{}, ErrChatProjectStorage
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO chat_project_files(
			id, project_id, original_name, stored_name, content_type, size_bytes, status, error, created_at, indexed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, file.ID, file.ProjectID, file.OriginalName, file.StoredName,
		file.ContentType, file.SizeBytes, file.Status, file.Error, file.CreatedAt.UnixNano(), timeToNanos(file.IndexedAt))
	if err != nil {
		return ChatProjectFile{}, fmt.Errorf("memory: create project file: %w", err)
	}
	return file, tx.Commit()
}

func (s *SQLiteStore) FailChatProjectFileIndex(ctx context.Context, id, message string) (ChatProjectFile, error) {
	row := s.db.QueryRowContext(sqliteContext(ctx), `
		UPDATE chat_project_files SET status = 'failed', error = ? WHERE id = ?
		RETURNING id, project_id, original_name, stored_name, content_type, size_bytes, status, error, created_at, indexed_at`,
		strings.TrimSpace(message), strings.TrimSpace(id))
	file, err := scanChatProjectFile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ChatProjectFile{}, ErrChatProjectFileNotFound
	}
	return file, err
}

// InterruptChatProjectIndexes runs before Launcher accepts uploads.
func (s *SQLiteStore) InterruptChatProjectIndexes(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "UPDATE chat_project_files SET status = 'interrupted', error = '' WHERE status IN ('processing', 'reindexing')")
	return err
}

func (s *SQLiteStore) BeginChatProjectFileReindex(ctx context.Context, projectID, fileID string) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE chat_project_files SET status = 'reindexing', error = ''
		WHERE project_id = ? AND id = ? AND status NOT IN ('processing', 'reindexing')`, projectID, fileID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func (s *SQLiteStore) ListChatProjectFiles(ctx context.Context, projectID string) ([]ChatProjectFile, error) {
	rows, err := s.db.QueryContext(sqliteContext(ctx), `
		SELECT id, project_id, original_name, stored_name, content_type, size_bytes, status, error, created_at, indexed_at
		FROM chat_project_files WHERE project_id = ? ORDER BY created_at, id`, strings.TrimSpace(projectID))
	if err != nil {
		return nil, fmt.Errorf("memory: list project files: %w", err)
	}
	defer rows.Close()
	files := make([]ChatProjectFile, 0)
	for rows.Next() {
		file, err := scanChatProjectFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func (s *SQLiteStore) GetChatProjectFile(ctx context.Context, projectID, fileID string) (ChatProjectFile, error) {
	row := s.db.QueryRowContext(sqliteContext(ctx), `
		SELECT id, project_id, original_name, stored_name, content_type, size_bytes, status, error, created_at, indexed_at
		FROM chat_project_files WHERE project_id = ? AND id = ?`, strings.TrimSpace(projectID), strings.TrimSpace(fileID))
	file, err := scanChatProjectFile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ChatProjectFile{}, ErrChatProjectFileNotFound
	}
	return file, err
}

func (s *SQLiteStore) DeleteChatProjectFile(ctx context.Context, projectID, fileID string) error {
	projectID, fileID = strings.TrimSpace(projectID), strings.TrimSpace(fileID)
	return s.deleteChatProjectData(ctx, projectID+"/"+fileID, ErrChatProjectFileNotFound,
		`DELETE FROM chat_project_files WHERE project_id = ? AND id = ? RETURNING stored_name`, projectID, fileID)
}

func (s *SQLiteStore) ReplaceChatProjectFileChunks(ctx context.Context, projectID, fileID string, chunks []ChatProjectChunk, indexedAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin project file index: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		UPDATE chat_project_files SET status = 'ready', error = '', indexed_at = ?
		WHERE project_id = ? AND id = ?`, timeToNanos(indexedAt), projectID, fileID)
	if err != nil {
		return fmt.Errorf("memory: mark project file ready: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrChatProjectFileNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM chat_project_file_chunks WHERE file_id = ?`, fileID); err != nil {
		return fmt.Errorf("memory: clear project file chunks: %w", err)
	}
	for i, chunk := range chunks {
		if strings.TrimSpace(chunk.Content) == "" {
			continue
		}
		ordinal := chunk.Ordinal
		if ordinal == 0 {
			ordinal = i + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chat_project_file_chunks(file_id, project_id, ordinal, locator, content, token_count)
			VALUES (?, ?, ?, ?, ?, ?)`, fileID, projectID, ordinal, chunk.Locator, chunk.Content, chunk.TokenCount); err != nil {
			return fmt.Errorf("memory: insert project file chunk: %w", err)
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) ChatProjectFileChunks(ctx context.Context, projectID, fileID string) ([]ChatProjectChunk, error) {
	rows, err := s.db.QueryContext(sqliteContext(ctx), `
		SELECT ordinal, locator, content, token_count FROM chat_project_file_chunks
		WHERE project_id = ? AND file_id = ? ORDER BY ordinal, id`, strings.TrimSpace(projectID), strings.TrimSpace(fileID))
	if err != nil {
		return nil, fmt.Errorf("memory: load project file chunks: %w", err)
	}
	defer rows.Close()
	chunks := make([]ChatProjectChunk, 0)
	for rows.Next() {
		var chunk ChatProjectChunk
		if err := rows.Scan(&chunk.Ordinal, &chunk.Locator, &chunk.Content, &chunk.TokenCount); err != nil {
			return nil, fmt.Errorf("memory: scan project file chunk: %w", err)
		}
		chunks = append(chunks, chunk)
	}
	return chunks, rows.Err()
}

func (s *SQLiteStore) SearchChatProjectChunks(ctx context.Context, projectID, query string, limit int) ([]ChatProjectChunkMatch, error) {
	projectID = strings.TrimSpace(projectID)
	query = strings.TrimSpace(query)
	if projectID == "" || query == "" {
		return []ChatProjectChunkMatch{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	matches := make([]ChatProjectChunkMatch, 0)
	seen := make(map[int64]struct{})
	ftsQuery := chatProjectFTSQuery(query)
	if ftsQuery != "" {
		rows, err := s.db.QueryContext(sqliteContext(ctx), `
			SELECT c.id, c.file_id, c.project_id, f.original_name, c.ordinal, c.locator, c.content, c.token_count,
				bm25(chat_project_file_chunks_fts) AS rank
			FROM chat_project_file_chunks_fts
			JOIN chat_project_file_chunks c ON c.id = chat_project_file_chunks_fts.chunk_id
			JOIN chat_project_files f ON f.id = c.file_id
			WHERE chat_project_file_chunks_fts MATCH ? AND c.project_id = ? AND (f.status = 'ready' OR f.indexed_at > 0)
			ORDER BY rank, c.id LIMIT ?`, ftsQuery, projectID, limit)
		if err == nil {
			for rows.Next() {
				match, err := scanChatProjectChunkMatch(rows)
				if err != nil {
					rows.Close()
					return nil, err
				}
				seen[match.ChunkID] = struct{}{}
				matches = append(matches, match)
			}
			if err := rows.Close(); err != nil {
				return nil, err
			}
		}
	}
	if len(matches) >= min(limit, 8) {
		return matches, nil
	}
	rows, err := s.db.QueryContext(sqliteContext(ctx), `
		SELECT c.id, c.file_id, c.project_id, f.original_name, c.ordinal, c.locator, c.content, c.token_count, 0
		FROM chat_project_file_chunks c JOIN chat_project_files f ON f.id = c.file_id
		WHERE c.project_id = ? AND (f.status = 'ready' OR f.indexed_at > 0) AND instr(lower(c.content), lower(?)) > 0
		ORDER BY c.file_id, c.ordinal LIMIT ?`, projectID, query, limit)
	if err != nil {
		return nil, fmt.Errorf("memory: fallback project chunk search: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		match, err := scanChatProjectChunkMatch(rows)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[match.ChunkID]; ok {
			continue
		}
		matches = append(matches, match)
		if len(matches) >= limit {
			break
		}
	}
	return matches, rows.Err()
}

func (s *SQLiteStore) ReplaceChatProjectTurnSources(ctx context.Context, sessionID, turnID string, sources []ChatProjectTurnSource) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin turn project sources: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM chat_project_turn_sources WHERE session_id = ? AND turn_id = ?`, sessionID, turnID); err != nil {
		return fmt.Errorf("memory: clear turn project sources: %w", err)
	}
	for i, source := range sources {
		ordinal := source.Ordinal
		if ordinal == 0 {
			ordinal = i + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chat_project_turn_sources(
				session_id, turn_id, ordinal, project_id, file_id, filename, locator, snippet
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, sessionID, turnID, ordinal, source.ProjectID, source.FileID,
			source.Filename, source.Locator, source.Snippet); err != nil {
			return fmt.Errorf("memory: save turn project source: %w", err)
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) ChatProjectTurnSources(ctx context.Context, sessionID string, turnIDs []string) (map[string][]ChatProjectTurnSource, error) {
	result := make(map[string][]ChatProjectTurnSource)
	if len(turnIDs) == 0 {
		return result, nil
	}
	placeholders := make([]string, len(turnIDs))
	args := make([]any, 0, len(turnIDs)+1)
	args = append(args, strings.TrimSpace(sessionID))
	for i, turnID := range turnIDs {
		placeholders[i] = "?"
		args = append(args, strings.TrimSpace(turnID))
	}
	rows, err := s.db.QueryContext(sqliteContext(ctx), `
		SELECT s.session_id, s.turn_id, s.ordinal, s.project_id, s.file_id, s.filename, s.locator, s.snippet,
			CASE WHEN f.status = 'ready' AND p.id IS NOT NULL THEN 1 ELSE 0 END
		FROM chat_project_turn_sources s
		LEFT JOIN chat_projects p ON p.id = s.project_id
		LEFT JOIN chat_project_files f ON f.project_id = s.project_id AND f.id = s.file_id
		WHERE s.session_id = ? AND s.turn_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY s.turn_id, s.ordinal`, args...)
	if err != nil {
		return nil, fmt.Errorf("memory: load turn project sources: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var source ChatProjectTurnSource
		var contentAvailable int
		if err := rows.Scan(&source.SessionID, &source.TurnID, &source.Ordinal, &source.ProjectID, &source.FileID,
			&source.Filename, &source.Locator, &source.Snippet, &contentAvailable); err != nil {
			return nil, fmt.Errorf("memory: scan turn project source: %w", err)
		}
		source.ContentAvailable = contentAvailable == 1
		result[source.TurnID] = append(result[source.TurnID], source)
	}
	return result, rows.Err()
}
