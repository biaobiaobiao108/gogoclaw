package appstate

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func openTempStore(t *testing.T, dir string) *Store {
	t.Helper()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestStorePutGetOverwriteDelete(t *testing.T) {
	store := openTempStore(t, t.TempDir())

	if err := store.Put("ns", "key", []byte("v1")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, err := store.Get("ns", "key")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !bytes.Equal(got, []byte("v1")) {
		t.Fatalf("Get = %q, want %q", got, "v1")
	}

	if err := store.Put("ns", "key", []byte("v2")); err != nil {
		t.Fatalf("Put overwrite: %v", err)
	}
	got, err = store.Get("ns", "key")
	if err != nil {
		t.Fatalf("Get after overwrite: %v", err)
	}
	if !bytes.Equal(got, []byte("v2")) {
		t.Fatalf("Get after overwrite = %q, want %q", got, "v2")
	}

	if err := store.Delete("ns", "key"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err = store.Get("ns", "key")
	if err != nil {
		t.Fatalf("Get after delete: %v", err)
	}
	if got != nil {
		t.Fatalf("Get after delete = %q, want nil", got)
	}
}

func TestStoreGetMissingReturnsNil(t *testing.T) {
	store := openTempStore(t, t.TempDir())
	got, err := store.Get("ns", "missing")
	if err != nil {
		t.Fatalf("Get missing: %v", err)
	}
	if got != nil {
		t.Fatalf("Get missing = %q, want nil", got)
	}
}

func TestStoreNamespacesAreIsolated(t *testing.T) {
	store := openTempStore(t, t.TempDir())
	if err := store.Put("a", "key", []byte("from-a")); err != nil {
		t.Fatalf("Put a: %v", err)
	}
	if err := store.Put("b", "key", []byte("from-b")); err != nil {
		t.Fatalf("Put b: %v", err)
	}
	if err := store.Delete("a", "key"); err != nil {
		t.Fatalf("Delete a: %v", err)
	}
	got, err := store.Get("b", "key")
	if err != nil {
		t.Fatalf("Get b: %v", err)
	}
	if !bytes.Equal(got, []byte("from-b")) {
		t.Fatalf("Get b = %q, want %q", got, "from-b")
	}
}

func TestStorePersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	store := openTempStore(t, dir)
	if err := store.Put("ns", "key", []byte("persisted")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reopened := openTempStore(t, dir)
	got, err := reopened.Get("ns", "key")
	if err != nil {
		t.Fatalf("Get after reopen: %v", err)
	}
	if !bytes.Equal(got, []byte("persisted")) {
		t.Fatalf("Get after reopen = %q, want %q", got, "persisted")
	}
}

func TestStoreDatabaseFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes are not meaningful on Windows")
	}
	dir := t.TempDir()
	store := openTempStore(t, dir)
	if err := store.Put("ns", "key", []byte("v")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "sessions.db"))
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("sessions.db mode = %o, want %o", perm, 0o600)
	}
}
