package fileutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadFileSharedRespectsLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.txt")
	if err := os.WriteFile(path, []byte("0123456789"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	data, err := ReadFileShared(path, 4)
	if !errors.Is(err, ErrReadFileTooLarge) {
		t.Fatalf("expected ErrReadFileTooLarge, got data=%q err=%v", data, err)
	}

	data, err = ReadFileShared(path, 10)
	if err != nil {
		t.Fatalf("read at limit: %v", err)
	}
	if string(data) != "0123456789" {
		t.Fatalf("content = %q, want %q", data, "0123456789")
	}
}
