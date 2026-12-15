package memory

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteMigrationBacksUpBeforeUpgrade(t *testing.T) {
	dir := t.TempDir()
	store, err := NewSQLiteStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("PRAGMA user_version = 5"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenSQLiteStore(dir)
	if err != nil {
		t.Fatalf("OpenSQLiteStore after downgrade: %v", err)
	}
	version, err := reopened.readSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	if version != sqliteSchemaVersion {
		t.Fatalf("schema version = %d, want %d", version, sqliteSchemaVersion)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	backup := ""
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), sqliteSessionFilename+".before-migration-") {
			backup = filepath.Join(dir, entry.Name())
			break
		}
	}
	if backup == "" {
		t.Fatalf("migration backup not found in %v", entries)
	}
	if _, err := CheckSQLiteIntegrity(context.Background(), backup, false); err != nil {
		t.Fatalf("migration backup is invalid: %v", err)
	}
}

func TestSQLiteMigrationFailureLeavesCorruptDatabaseUntouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, sqliteSessionFilename)
	original := []byte("not a sqlite database")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSQLiteStore(dir); err == nil {
		t.Fatal("expected corrupt database startup to fail")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(original) {
		t.Fatalf("failed migration changed the database: got %q", after)
	}
}
