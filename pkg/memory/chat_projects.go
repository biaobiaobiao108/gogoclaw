package memory

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	ChatProjectNameMaxRunes         = 64
	ChatProjectInstructionsMaxRunes = 16000
	ChatProjectMaxFiles             = 200
	ChatProjectMaxBytes             = 256 << 20
)

var (
	ErrChatProjectNotFound     = errors.New("chat project not found")
	ErrChatProjectNameExists   = errors.New("chat project name already exists")
	ErrChatProjectFileNotFound = errors.New("chat project file not found")
	ErrChatProjectFileCount    = errors.New("chat project file count limit reached")
	ErrChatProjectStorage      = errors.New("chat project storage limit reached")
)

type ChatProject struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Instructions string    `json:"instructions"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	SessionCount int       `json:"session_count,omitempty"`
	FileCount    int       `json:"file_count,omitempty"`
}

type ChatProjectFile struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"project_id"`
	OriginalName string    `json:"filename"`
	StoredName   string    `json:"stored_name"`
	ContentType  string    `json:"content_type"`
	SizeBytes    int64     `json:"size_bytes"`
	Status       string    `json:"status"`
	Error        string    `json:"error,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	IndexedAt    time.Time `json:"indexed_at,omitzero"`
}

type ChatProjectChunk struct {
	Ordinal    int    `json:"ordinal"`
	Locator    string `json:"locator"`
	Content    string `json:"content"`
	TokenCount int    `json:"token_count"`
}

type ChatProjectChunkMatch struct {
	ChunkID    int64
	FileID     string
	ProjectID  string
	Filename   string
	Ordinal    int
	Locator    string
	Content    string
	TokenCount int
	Rank       float64
}

type ChatProjectTurnSource struct {
	SessionID        string `json:"session_id"`
	TurnID           string `json:"turn_id"`
	ProjectID        string `json:"project_id"`
	FileID           string `json:"file_id"`
	Filename         string `json:"filename"`
	Locator          string `json:"locator,omitempty"`
	Snippet          string `json:"snippet,omitempty"`
	Ordinal          int    `json:"ordinal"`
	ContentAvailable bool   `json:"content_available,omitempty"`
}

func NewChatProjectID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("memory: generate chat project id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func NormalizeChatProjectName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("project name is required")
	}
	if len([]rune(name)) > ChatProjectNameMaxRunes {
		return "", fmt.Errorf("project name must be at most %d characters", ChatProjectNameMaxRunes)
	}
	if strings.ContainsAny(name, "\r\n\x00") {
		return "", fmt.Errorf("project name must be a single line")
	}
	return name, nil
}

func NormalizeChatProjectInstructions(instructions string) (string, error) {
	instructions = strings.TrimSpace(instructions)
	if len([]rune(instructions)) > ChatProjectInstructionsMaxRunes {
		return "", fmt.Errorf("project instructions must be at most %d characters", ChatProjectInstructionsMaxRunes)
	}
	return instructions, nil
}

func (s *SQLiteStore) ListChatProjects(ctx context.Context) ([]ChatProject, error) {
	rows, err := s.db.QueryContext(sqliteContext(ctx), `
		SELECT p.id, p.name, p.instructions, p.created_at, p.updated_at,
			(SELECT count(*) FROM chat_session_projects sp WHERE sp.project_id = p.id),
			(SELECT count(*) FROM chat_project_files pf WHERE pf.project_id = p.id)
		FROM chat_projects p ORDER BY p.name COLLATE NOCASE, p.id`)
	if err != nil {
		return nil, fmt.Errorf("memory: list chat projects: %w", err)
	}
	defer rows.Close()
	projects := make([]ChatProject, 0)
	for rows.Next() {
		project, err := scanChatProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("memory: iterate chat projects: %w", err)
	}
	return projects, nil
}

func (s *SQLiteStore) GetChatProject(ctx context.Context, id string) (ChatProject, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ChatProject{}, ErrChatProjectNotFound
	}
	row := s.db.QueryRowContext(sqliteContext(ctx), `
		SELECT p.id, p.name, p.instructions, p.created_at, p.updated_at,
			(SELECT count(*) FROM chat_session_projects sp WHERE sp.project_id = p.id),
			(SELECT count(*) FROM chat_project_files pf WHERE pf.project_id = p.id)
		FROM chat_projects p WHERE p.id = ?`, id)
	project, err := scanChatProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ChatProject{}, ErrChatProjectNotFound
	}
	return project, err
}

func (s *SQLiteStore) CreateChatProject(ctx context.Context, name, instructions string) (ChatProject, error) {
	name, err := NormalizeChatProjectName(name)
	if err != nil {
		return ChatProject{}, err
	}
	instructions, err = NormalizeChatProjectInstructions(instructions)
	if err != nil {
		return ChatProject{}, err
	}
	id, err := NewChatProjectID()
	if err != nil {
		return ChatProject{}, err
	}
	now := time.Now()
	_, err = s.db.ExecContext(sqliteContext(ctx), `
		INSERT INTO chat_projects(id, name, instructions, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`, id, name, instructions, now.UnixNano(), now.UnixNano())
	if err != nil {
		if isChatProjectNameConflict(err) {
			return ChatProject{}, ErrChatProjectNameExists
		}
		return ChatProject{}, fmt.Errorf("memory: create chat project: %w", err)
	}
	return ChatProject{ID: id, Name: name, Instructions: instructions, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *SQLiteStore) UpdateChatProject(ctx context.Context, id, name, instructions string) (ChatProject, error) {
	id = strings.TrimSpace(id)
	current, err := s.GetChatProject(ctx, id)
	if err != nil {
		return ChatProject{}, err
	}
	if name != "" {
		current.Name, err = NormalizeChatProjectName(name)
		if err != nil {
			return ChatProject{}, err
		}
	}
	current.Instructions, err = NormalizeChatProjectInstructions(instructions)
	if err != nil {
		return ChatProject{}, err
	}
	now := time.Now()
	_, err = s.db.ExecContext(sqliteContext(ctx), `
		UPDATE chat_projects SET name = ?, instructions = ?, updated_at = ? WHERE id = ?`,
		current.Name, current.Instructions, now.UnixNano(), id)
	if err != nil {
		if isChatProjectNameConflict(err) {
			return ChatProject{}, ErrChatProjectNameExists
		}
		return ChatProject{}, fmt.Errorf("memory: update chat project: %w", err)
	}
	current.UpdatedAt = now
	return current, nil
}

const chatProjectCleanupNamespace = "chat_project_cleanup"

func (s *SQLiteStore) DeleteChatProject(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	return s.deleteChatProjectData(ctx, id, ErrChatProjectNotFound,
		`DELETE FROM chat_projects WHERE id = ? RETURNING id`, id)
}

func (s *SQLiteStore) PendingChatProjectCleanup(ctx context.Context) (map[string][]byte, error) {
	return s.ListAppState(ctx, chatProjectCleanupNamespace)
}

func (s *SQLiteStore) ChatProjectCleanup(ctx context.Context, key string) (string, error) {
	value, err := s.GetAppState(ctx, chatProjectCleanupNamespace, key)
	return string(value), err
}

func (s *SQLiteStore) CompleteChatProjectCleanup(ctx context.Context, key string) error {
	return s.DeleteAppState(ctx, chatProjectCleanupNamespace, key)
}

func (s *SQLiteStore) deleteChatProjectData(ctx context.Context, key string, missing error, query string, args ...any) error {
	ctx = sqliteContext(ctx)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var target string
	err = tx.QueryRowContext(ctx, query, args...).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return missing
	}
	if err != nil {
		return fmt.Errorf("memory: delete project data: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_state(namespace, state_key, value) VALUES (?, ?, ?)`,
		chatProjectCleanupNamespace, key, []byte(target)); err != nil {
		return fmt.Errorf("memory: record project cleanup: %w", err)
	}
	return tx.Commit()
}

func (s *SQLiteStore) SetSessionChatProject(ctx context.Context, sessionID, projectID string) error {
	sessionID = strings.TrimSpace(sessionID)
	projectID = strings.TrimSpace(projectID)
	if sessionID == "" {
		return fmt.Errorf("session id is required")
	}
	if projectID == "" {
		if _, err := s.db.ExecContext(sqliteContext(ctx),
			`DELETE FROM chat_session_projects WHERE session_id = ?`, sessionID); err != nil {
			return fmt.Errorf("memory: clear session chat project: %w", err)
		}
		return nil
	}
	if _, err := s.GetChatProject(ctx, projectID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(sqliteContext(ctx), `
		INSERT INTO chat_session_projects(session_id, project_id, created_at) VALUES (?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET project_id = excluded.project_id, created_at = excluded.created_at`,
		sessionID, projectID, time.Now().UnixNano()); err != nil {
		return fmt.Errorf("memory: assign session chat project: %w", err)
	}
	return nil
}

func (s *SQLiteStore) SessionChatProject(ctx context.Context, sessionID string) (*ChatProject, error) {
	row := s.db.QueryRowContext(sqliteContext(ctx), `
		SELECT p.id, p.name, p.instructions, p.created_at, p.updated_at,
			(SELECT count(*) FROM chat_session_projects sp2 WHERE sp2.project_id = p.id),
			(SELECT count(*) FROM chat_project_files pf WHERE pf.project_id = p.id)
		FROM chat_session_projects sp JOIN chat_projects p ON p.id = sp.project_id
		WHERE sp.session_id = ?`, strings.TrimSpace(sessionID))
	project, err := scanChatProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &project, nil
}

func (s *SQLiteStore) SessionChatProjectIDs(ctx context.Context, sessionIDs []string) (map[string]ChatProject, error) {
	result := make(map[string]ChatProject)
	if len(sessionIDs) == 0 {
		return result, nil
	}
	placeholders := make([]string, len(sessionIDs))
	args := make([]any, len(sessionIDs))
	for i, id := range sessionIDs {
		placeholders[i] = "?"
		args[i] = strings.TrimSpace(id)
	}
	query := `SELECT sp.session_id, p.id, p.name, p.instructions, p.created_at, p.updated_at, 0, 0
		FROM chat_session_projects sp JOIN chat_projects p ON p.id = sp.project_id
		WHERE sp.session_id IN (` + strings.Join(placeholders, ",") + `)`
	rows, err := s.db.QueryContext(sqliteContext(ctx), query, args...)
	if err != nil {
		return nil, fmt.Errorf("memory: load session chat projects: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sessionID string
		var project ChatProject
		var created, updated int64
		if err := rows.Scan(&sessionID, &project.ID, &project.Name, &project.Instructions, &created, &updated,
			&project.SessionCount, &project.FileCount); err != nil {
			return nil, fmt.Errorf("memory: scan session chat project: %w", err)
		}
		project.CreatedAt = time.Unix(0, created)
		project.UpdatedAt = time.Unix(0, updated)
		result[sessionID] = project
	}
	return result, rows.Err()
}
