package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
)

func (s *SQLiteStore) SetTurn(ctx context.Context, key string, turn json.RawMessage) error {
	ctx = sqliteContext(ctx)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin turn update: %w", err)
	}
	defer tx.Rollback()
	now := time.Now()
	if err := ensureSQLiteSession(ctx, tx, key, now); err != nil {
		return err
	}
	var previous []byte
	var turnHistory any
	if err := tx.QueryRowContext(ctx, "SELECT turn_json FROM session_meta WHERE session_key = ?", key).Scan(&previous); err != nil {
		return err
	}
	turn = cloneRawJSON(turn)
	if len(previous) > 0 {
		var old, next struct {
			TurnID string            `json:"turn_id"`
			Usage  *bus.ContextUsage `json:"usage"`
		}
		if err := json.Unmarshal(previous, &old); err != nil {
			return err
		}
		if err := json.Unmarshal(turn, &next); err != nil {
			return err
		}
		if old.TurnID == next.TurnID && old.Usage != nil {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(turn, &fields); err != nil {
				return err
			}
			fields["usage"], err = json.Marshal(bus.PreserveUsageTotals(next.Usage, old.Usage))
			if err != nil {
				return err
			}
			turn, err = json.Marshal(fields)
			if err != nil {
				return err
			}
		}
		if old.TurnID != "" && old.TurnID != next.TurnID {
			var archived map[string]json.RawMessage
			if err := json.Unmarshal(previous, &archived); err != nil {
				return err
			}
			delete(archived, "delivery")
			delete(archived, "deliveries")
			history, err := json.Marshal(archived)
			if err != nil {
				return err
			}
			var rawHistory []byte
			if err := tx.QueryRowContext(ctx, "SELECT turn_history_json FROM session_meta WHERE session_key = ?", key).Scan(&rawHistory); err != nil {
				return err
			}
			var snapshots []json.RawMessage
			if err := json.Unmarshal(rawHistory, &snapshots); err != nil {
				return err
			}
			snapshots = append(snapshots, history)
			if overflow := len(snapshots) - maxStoredTurnHistory; overflow > 0 {
				snapshots = snapshots[overflow:]
			}
			turnHistory, err = json.Marshal(snapshots)
			if err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE session_meta
		SET turn_json = ?, turn_history_json = COALESCE(?, turn_history_json), updated_at = ?
		WHERE session_key = ?`,
		nilIfEmpty(turn), turnHistory, now.UnixNano(), key,
	); err != nil {
		return fmt.Errorf("memory: store turn checkpoint: %w", err)
	}
	return tx.Commit()
}

func (s *SQLiteStore) ClearTurns(ctx context.Context, key string) error {
	ctx = sqliteContext(ctx)
	_, err := s.db.ExecContext(ctx,
		`UPDATE session_meta SET turn_json = NULL, turn_history_json = '[]' WHERE session_key = ?`, key)
	if err != nil {
		return fmt.Errorf("memory: clear turn checkpoints: %w", err)
	}
	return nil
}

func (s *SQLiteStore) UpdateTurnUsage(key, turnID string, usage *bus.ContextUsage) error {
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin turn usage: %w", err)
	}
	defer tx.Rollback()
	meta, err := s.getSessionMeta(ctx, tx, key)
	if err != nil {
		return err
	}
	update := func(raw *json.RawMessage) error {
		if len(*raw) == 0 {
			return nil
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(*raw, &fields); err != nil {
			return err
		}
		var id string
		if err := json.Unmarshal(fields["turn_id"], &id); err != nil {
			return err
		}
		if id != turnID {
			return nil
		}
		var current *bus.ContextUsage
		if rawUsage := fields["usage"]; len(rawUsage) > 0 {
			if err := json.Unmarshal(rawUsage, &current); err != nil {
				return err
			}
		}
		fields["usage"], err = json.Marshal(bus.PreserveUsageTotals(current, usage))
		if err != nil {
			return err
		}
		*raw, err = json.Marshal(fields)
		return err
	}
	if err := update(&meta.Turn); err != nil {
		return err
	}
	for i := range meta.TurnHistory {
		if err := update(&meta.TurnHistory[i]); err != nil {
			return err
		}
	}
	turnHistory, err := json.Marshal(meta.TurnHistory)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE session_meta SET turn_json = ?, turn_history_json = ? WHERE session_key = ?`,
		nilIfEmpty(meta.Turn), turnHistory, key,
	); err != nil {
		return fmt.Errorf("memory: update turn usage: %w", err)
	}
	return tx.Commit()
}
