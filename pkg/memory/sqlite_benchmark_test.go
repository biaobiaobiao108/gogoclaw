package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

func BenchmarkSQLiteStoreTranscriptPage10000(b *testing.B) {
	store, err := NewSQLiteStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	if err := store.AddMessage(ctx, "benchmark", "user", "seed"); err != nil {
		b.Fatal(err)
	}
	payload, err := json.Marshal(providers.Message{Role: "user", Content: "history message"})
	if err != nil {
		b.Fatal(err)
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO session_messages(session_key, role, content, payload_json) VALUES (?, ?, ?, ?)`)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 9_999; i++ {
		if _, err := stmt.ExecContext(ctx, "benchmark", "user", "history message", payload); err != nil {
			b.Fatal(err)
		}
	}
	if err := stmt.Close(); err != nil {
		b.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		page, err := store.GetTranscriptPage(ctx, "benchmark", 50, 0)
		if err != nil {
			b.Fatal(err)
		}
		if len(page.Messages) != 50 || !page.HasMore {
			b.Fatalf("unexpected page: messages=%d has_more=%v", len(page.Messages), page.HasMore)
		}
	}
}

func BenchmarkSQLiteListSessionMeta(b *testing.B) {
	store, err := NewSQLiteStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	const sessions = 1000
	const messagesPerSession = 10
	ctx := context.Background()
	seedSessionMetaBenchmark(b, ctx, store, sessions, messagesPerSession)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		metas, err := store.ListSessionMeta(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if len(metas) != sessions {
			b.Fatalf("len(metas) = %d, want %d", len(metas), sessions)
		}
	}
}

func BenchmarkSQLiteListSessionRefMeta(b *testing.B) {
	store, err := NewSQLiteStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	const sessions = 1000
	const messagesPerSession = 10
	ctx := context.Background()
	seedSessionMetaBenchmark(b, ctx, store, sessions, messagesPerSession)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		metas, err := store.ListSessionRefMeta(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if len(metas) != sessions {
			b.Fatalf("len(metas) = %d, want %d", len(metas), sessions)
		}
	}
}

func seedSessionMetaBenchmark(
	b *testing.B,
	ctx context.Context,
	store *SQLiteStore,
	sessions int,
	messagesPerSession int,
) {
	b.Helper()
	for sessionIndex := 0; sessionIndex < sessions; sessionIndex++ {
		key := fmt.Sprintf("session-%04d", sessionIndex)
		messages := make([]providers.Message, messagesPerSession)
		for messageIndex := range messages {
			messages[messageIndex] = providers.Message{
				Role:    "user",
				Content: fmt.Sprintf("message-%d-%d", sessionIndex, messageIndex),
			}
		}
		if err := store.SetHistory(ctx, key, messages); err != nil {
			b.Fatal(err)
		}
		if err := store.UpsertSessionMeta(ctx, key, nil, []string{key + "-alias"}); err != nil {
			b.Fatal(err)
		}
	}
}
