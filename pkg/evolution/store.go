package evolution

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"

	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
)

type Store struct {
	paths Paths
}

func NewStore(paths Paths) *Store {
	return &Store{paths: paths}
}

var storeFileLocks sync.Map

func (s *Store) AppendLearningRecord(ctx context.Context, record LearningRecord) error {
	switch record.Kind {
	case RecordKindPattern, legacyRecordKindRule:
		return s.AppendPatternRecords([]LearningRecord{record})
	default:
		return s.AppendTaskRecord(ctx, record)
	}
}

func (s *Store) AppendLearningRecords(records []LearningRecord) error {
	taskRecords := make([]LearningRecord, 0, len(records))
	patternRecords := make([]LearningRecord, 0, len(records))
	for _, record := range records {
		switch record.Kind {
		case RecordKindPattern, legacyRecordKindRule:
			patternRecords = append(patternRecords, record)
		default:
			taskRecords = append(taskRecords, record)
		}
	}
	if err := s.AppendTaskRecords(context.Background(), taskRecords); err != nil {
		return err
	}
	return s.AppendPatternRecords(patternRecords)
}

func (s *Store) AppendTaskRecord(ctx context.Context, record LearningRecord) error {
	return s.AppendTaskRecords(ctx, []LearningRecord{record})
}

func (s *Store) AppendTaskRecords(ctx context.Context, records []LearningRecord) error {
	return s.appendRecords(ctx, s.paths.TaskRecords, records)
}

func (s *Store) AppendPatternRecords(records []LearningRecord) error {
	return s.appendRecords(context.Background(), s.paths.PatternRecords, records)
}

func (s *Store) stateKey(path string) string {
	key, err := filepath.Rel(s.paths.RootDir, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(key)
}

func (s *Store) readState(path string) ([]byte, error) {
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return db.GetAppState(nil, "evolution", s.stateKey(path))
}

func (s *Store) writeState(path string, data []byte) error {
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return err
	}
	defer db.Close()
	return db.SetAppState(nil, "evolution", s.stateKey(path), data)
}

func (s *Store) appendRecords(ctx context.Context, path string, records []LearningRecord) error {
	if len(records) == 0 {
		return nil
	}
	unlock := lockStoreFile(path)
	defer unlock()
	return s.writeRecords(ctx, path, records, false)
}

func (s *Store) writeRecords(ctx context.Context, path string, records []LearningRecord, replace bool) error {
	payloads := make([][]byte, 0, len(records))
	for _, record := range records {
		if path == s.paths.TaskRecords {
			record.DiscoveryKey = discoveryTaskKey(record)
		}
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		payloads = append(payloads, data)
	}
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return err
	}
	defer db.Close()
	return db.WriteEvolutionRecords(ctx, s.stateKey(path), payloads, replace)
}

func (s *Store) LoadLearningRecords() ([]LearningRecord, error) {
	taskRecords, err := s.LoadTaskRecords()
	if err != nil {
		return nil, err
	}
	patternRecords, err := s.LoadPatternRecords()
	if err != nil {
		return nil, err
	}
	return append(taskRecords, patternRecords...), nil
}

func (s *Store) LoadTaskRecords() ([]LearningRecord, error) {
	records, err := s.loadRecordsFromPath(s.paths.TaskRecords)
	if err != nil {
		return nil, err
	}
	return mergeLearningRecordsByID(nil, records), nil
}

func (s *Store) loadPendingTasks(ctx context.Context, limit int) ([]LearningRecord, error) {
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	payloads, err := db.ListPendingEvolutionTasks(ctx, s.stateKey(s.paths.TaskRecords), s.paths.Workspace, limit)
	if err != nil {
		return nil, err
	}
	return decodeLearningRecords(payloads)
}

func (s *Store) loadTaskEvidence(ctx context.Context, ids []string) ([]LearningRecord, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	payloads, err := db.ListEvolutionTasksByIDs(ctx, s.stateKey(s.paths.TaskRecords), s.paths.Workspace, data)
	if err != nil {
		return nil, err
	}
	return decodeLearningRecords(payloads)
}

func (s *Store) loadRelatedTasks(ctx context.Context, window []LearningRecord, limit int) ([]LearningRecord, error) {
	if len(window) != limit {
		return nil, nil // A partial window already contains every pending task.
	}
	keys := make([]string, 0, len(window))
	ids := make([]string, 0, len(window))
	for _, record := range window {
		if key := discoveryTaskKey(record); key != "" {
			keys = append(keys, key)
		}
		ids = append(ids, record.ID)
	}
	encodedKeys, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	encodedIDs, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	payloads, err := db.ListRelatedEvolutionTasks(ctx, s.stateKey(s.paths.TaskRecords), s.paths.Workspace, string(encodedKeys), string(encodedIDs), limit)
	if err != nil {
		return nil, err
	}
	return decodeLearningRecords(payloads)
}

func (s *Store) SaveTaskDecisions(records []LearningRecord) error {
	if len(records) == 0 {
		return nil
	}
	type decision struct {
		ID           string `json:"id"`
		Workspace    string `json:"workspace"`
		ConsideredAt any    `json:"considered_at"`
		JudgedBy     string `json:"judged_by"`
		Success      *bool  `json:"success"`
		DiscoveryKey string `json:"discovery_key"`
	}
	updates := make([]decision, 0, len(records))
	for _, record := range records {
		updates = append(updates, decision{
			record.ID, record.WorkspaceID, record.ConsideredAt, record.JudgedBy, record.JudgedSuccess, discoveryTaskKey(record),
		})
	}
	data, err := json.Marshal(updates)
	if err != nil {
		return err
	}
	unlock := lockStoreFile(s.paths.TaskRecords)
	defer unlock()
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return err
	}
	defer db.Close()
	return db.UpdateEvolutionDecisions(s.stateKey(s.paths.TaskRecords), data)
}

func (s *Store) LoadPatternRecords() ([]LearningRecord, error) {
	records, err := s.loadRecordsFromPath(s.paths.PatternRecords)
	if err != nil {
		return nil, err
	}
	return mergeLearningRecordsByID(nil, records), nil
}

func (s *Store) loadRecordsFromPath(path string) ([]LearningRecord, error) {
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	payloads, err := db.ListEvolutionRecords(nil, s.stateKey(path))
	if err != nil {
		return nil, err
	}
	return decodeLearningRecords(payloads)
}

func decodeLearningRecords(payloads [][]byte) ([]LearningRecord, error) {
	records := make([]LearningRecord, 0, len(payloads))
	for _, payload := range payloads {
		var record LearningRecord
		if err := json.Unmarshal(payload, &record); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func (s *Store) SaveTaskRecords(records []LearningRecord) error {
	return s.saveRecords(s.paths.TaskRecords, records)
}

func (s *Store) MarkTaskRecordsClustered(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	target := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		target[id] = struct{}{}
	}
	if len(target) == 0 {
		return nil
	}

	unlock := lockStoreFile(s.paths.TaskRecords)
	defer unlock()

	keys := make([]string, 0, len(target))
	for id := range target {
		keys = append(keys, id)
	}
	data, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	db, err := memory.NewSQLiteStore(filepath.Join(s.paths.Workspace, "sessions"))
	if err != nil {
		return err
	}
	defer db.Close()
	return db.MarkEvolutionTasksClustered(s.stateKey(s.paths.TaskRecords), s.paths.Workspace, data)
}

func (s *Store) SavePatternRecords(records []LearningRecord) error {
	return s.saveRecords(s.paths.PatternRecords, records)
}

func (s *Store) MergePatternRecords(records []LearningRecord) error {
	if len(records) == 0 {
		return nil
	}

	unlock := lockStoreFile(s.paths.PatternRecords)
	defer unlock()

	current, err := s.loadRecordsFromPath(s.paths.PatternRecords)
	if err != nil {
		return err
	}
	merged := mergeLearningRecordsByID(mergeLearningRecordsByID(nil, current), records)
	return s.saveRecordsLocked(s.paths.PatternRecords, merged)
}

func (s *Store) saveRecords(path string, records []LearningRecord) error {
	unlock := lockStoreFile(path)
	defer unlock()

	return s.saveRecordsLocked(path, records)
}

func (s *Store) saveRecordsLocked(path string, records []LearningRecord) error {
	return s.writeRecords(context.Background(), path, records, true)
}

func mergeLearningRecordsByID(base, updates []LearningRecord) []LearningRecord {
	out := append([]LearningRecord(nil), base...)
	indexByID := make(map[string]int, len(out)+len(updates))
	for i, record := range out {
		key := learningRecordMergeKey(record)
		if key == "" {
			continue
		}
		indexByID[key] = i
	}
	for _, record := range updates {
		key := learningRecordMergeKey(record)
		if key == "" {
			out = append(out, record)
			continue
		}
		if idx, ok := indexByID[key]; ok {
			out[idx] = record
			continue
		}
		indexByID[key] = len(out)
		out = append(out, record)
	}
	return out
}

func learningRecordMergeKey(record LearningRecord) string {
	id := strings.TrimSpace(record.ID)
	if id == "" {
		return ""
	}
	return strings.TrimSpace(record.WorkspaceID) + "\x00" + id
}
