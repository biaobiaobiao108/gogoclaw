package fstools

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/fileutil"
)

// fileSystem abstracts reading, writing, and listing files, allowing both
// unrestricted (host filesystem) and sandbox (os.Root) implementations to share the same polymorphic interface.
type fileSystem interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
	WriteFileIfUnchanged(path string, expected, data []byte) error
	WriteFileNew(path string, data []byte) error
	Stat(path string) (fs.FileInfo, error)
	ReadDir(path string) ([]os.DirEntry, error)
	Open(path string) (fs.File, error)
	lockKey(path string) (string, error)
}

// hostFs is an unrestricted fileReadWriter that operates directly on the host filesystem.
type hostFs struct{}

func (h *hostFs) ReadFile(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to read file: file not found: %w", err)
		}
		if os.IsPermission(err) {
			return nil, fmt.Errorf("failed to read file: access denied: %w", err)
		}
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	return content, nil
}

func (h *hostFs) ReadDir(path string) ([]os.DirEntry, error) {
	return os.ReadDir(path)
}

func (h *hostFs) WriteFile(path string, data []byte) error {
	// Use unified atomic write utility with explicit sync for flash storage reliability.
	// Using 0o600 (owner read/write only) for secure default permissions.
	return fileutil.WriteFileAtomic(path, data, 0o600)
}

func (h *hostFs) WriteFileIfUnchanged(path string, expected, data []byte) error {
	return fileutil.WriteFileAtomicChecked(path, data, 0o600, func() error {
		current, err := fileutil.ReadFileShared(path, int64(len(expected)))
		if err != nil {
			if errors.Is(err, fileutil.ErrReadFileTooLarge) {
				return ErrFileChanged
			}
			return err
		}
		if !bytes.Equal(current, expected) {
			return ErrFileChanged
		}
		return nil
	})
}

func (h *hostFs) WriteFileNew(path string, data []byte) error {
	return fileutil.WriteFileAtomicChecked(path, data, 0o600, func() error {
		_, err := os.Stat(path)
		switch {
		case err == nil:
			return fmt.Errorf("file already exists: %w", fs.ErrExist)
		case errors.Is(err, fs.ErrNotExist):
			return nil
		default:
			return err
		}
	})
}

func (h *hostFs) Stat(path string) (fs.FileInfo, error) {
	return os.Stat(path)
}

func (h *hostFs) Open(path string) (fs.File, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to open file: file not found: %w", err)
		}
		if os.IsPermission(err) {
			return nil, fmt.Errorf("failed to open file: access denied: %w", err)
		}
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	return f, nil
}

func (h *hostFs) lockKey(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := resolvePathAgainstExistingAncestor(absPath); err == nil {
		return resolved, nil
	}
	return filepath.Clean(absPath), nil
}

// sandboxFs is a sandboxed fileSystem that operates within a strictly defined workspace using os.Root.
type sandboxFs struct {
	workspace string
}

func (r *sandboxFs) execute(path string, fn func(root *os.Root, relPath string) error) error {
	if r.workspace == "" {
		return fmt.Errorf("workspace is not defined")
	}

	root, err := os.OpenRoot(r.workspace)
	if err != nil {
		return fmt.Errorf("failed to open workspace: %w", err)
	}
	defer root.Close()

	relPath, err := getSafeRelPath(r.workspace, path)
	if err != nil {
		return err
	}

	// os.Root API on Windows only accepts forward slashes (/).
	relPath = normalizeRootRelPath(relPath)

	return fn(root, relPath)
}

func (r *sandboxFs) ReadFile(path string) ([]byte, error) {
	var content []byte
	err := r.execute(path, func(root *os.Root, relPath string) error {
		fileContent, err := root.ReadFile(relPath)
		if err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("failed to read file: file not found: %w", err)
			}
			// os.Root returns "escapes from parent" for paths outside the root
			if os.IsPermission(err) || strings.Contains(err.Error(), "escapes from parent") ||
				strings.Contains(err.Error(), "permission denied") {
				return fmt.Errorf("failed to read file: access denied: %w", err)
			}
			return fmt.Errorf("failed to read file: %w", err)
		}
		content = fileContent
		return nil
	})
	return content, err
}

func (r *sandboxFs) WriteFile(path string, data []byte) error {
	return r.writeFile(path, data, nil)
}

func (r *sandboxFs) WriteFileIfUnchanged(path string, expected, data []byte) error {
	return r.writeFile(path, data, func(root *os.Root, relPath string) error {
		current, err := root.ReadFile(relPath)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, expected) {
			return ErrFileChanged
		}
		return nil
	})
}

func (r *sandboxFs) WriteFileNew(path string, data []byte) error {
	return r.writeFile(path, data, func(root *os.Root, relPath string) error {
		_, err := root.Stat(relPath)
		switch {
		case err == nil:
			return fmt.Errorf("file already exists: %w", fs.ErrExist)
		case errors.Is(err, fs.ErrNotExist):
			return nil
		default:
			return err
		}
	})
}

func (r *sandboxFs) writeFile(
	path string,
	data []byte,
	check func(root *os.Root, relPath string) error,
) error {
	return r.execute(path, func(root *os.Root, relPath string) error {
		dir := pathpkg.Dir(relPath)
		if dir != "." && dir != "/" {
			if err := root.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("failed to create parent directories: %w", err)
			}
		}
		if check != nil {
			if err := check(root, relPath); err != nil {
				return err
			}
		}

		// Use atomic write pattern with explicit sync for flash storage reliability.
		// Using 0o600 (owner read/write only) for secure default permissions.
		tmpName := fmt.Sprintf(".tmp-%d-%d", os.Getpid(), time.Now().UnixNano())
		tmpRelPath := tmpName
		if dir != "." && dir != "/" {
			tmpRelPath = pathpkg.Join(dir, tmpName)
		}

		tmpFile, err := root.OpenFile(tmpRelPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			root.Remove(tmpRelPath)
			return fmt.Errorf("failed to open temp file: %w", err)
		}

		if _, err := tmpFile.Write(data); err != nil {
			_ = tmpFile.Close()
			root.Remove(tmpRelPath)
			return fmt.Errorf("failed to write temp file: %w", err)
		}

		// CRITICAL: Force sync to storage medium before rename.
		// This ensures data is physically written to disk, not just cached.
		if err := tmpFile.Sync(); err != nil {
			_ = tmpFile.Close()
			root.Remove(tmpRelPath)
			return fmt.Errorf("failed to sync temp file: %w", err)
		}

		if err := tmpFile.Close(); err != nil {
			root.Remove(tmpRelPath)
			return fmt.Errorf("failed to close temp file: %w", err)
		}

		if check != nil {
			if err := check(root, relPath); err != nil {
				root.Remove(tmpRelPath)
				return err
			}
		}
		if err := root.Rename(tmpRelPath, relPath); err != nil {
			root.Remove(tmpRelPath)
			return fmt.Errorf("failed to rename temp file over target: %w", err)
		}

		// On platforms that support directory sync, persist the destination
		// entry and any directories created above. Windows does not expose
		// portable directory syncing through os.File.Sync.
		if err := syncDirectoryHierarchy(root, dir); err != nil {
			return fmt.Errorf("failed to sync target directory: %w", err)
		}

		return nil
	})
}

func (r *sandboxFs) Stat(path string) (fs.FileInfo, error) {
	var info fs.FileInfo
	err := r.execute(path, func(root *os.Root, relPath string) error {
		var statErr error
		info, statErr = root.Stat(relPath)
		return statErr
	})
	return info, err
}

func (r *sandboxFs) lockKey(path string) (string, error) {
	relPath, err := getSafeRelPath(r.workspace, path)
	if err != nil {
		return "", err
	}
	fullPath := filepath.Join(r.workspace, filepath.FromSlash(relPath))
	if resolved, err := resolvePathAgainstExistingAncestor(fullPath); err == nil {
		return resolved, nil
	}
	return filepath.Clean(fullPath), nil
}

func syncDirectoryHierarchy(root *os.Root, dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}

	current := pathpkg.Clean(dir)
	for {
		dirFile, err := root.Open(current)
		if err != nil {
			return fmt.Errorf("open %q: %w", current, err)
		}
		syncErr := dirFile.Sync()
		closeErr := dirFile.Close()
		if syncErr != nil {
			return fmt.Errorf("sync %q: %w", current, syncErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close %q: %w", current, closeErr)
		}
		if current == "." || current == "/" {
			return nil
		}
		parent := pathpkg.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}

func (r *sandboxFs) ReadDir(path string) ([]os.DirEntry, error) {
	var entries []os.DirEntry
	err := r.execute(path, func(root *os.Root, relPath string) error {
		dirEntries, err := fs.ReadDir(root.FS(), relPath)
		if err != nil {
			return err
		}
		entries = dirEntries
		return nil
	})
	return entries, err
}

func (r *sandboxFs) Open(path string) (fs.File, error) {
	var f fs.File
	err := r.execute(path, func(root *os.Root, relPath string) error {
		file, err := root.Open(relPath)
		if err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("failed to open file: file not found: %w", err)
			}
			if os.IsPermission(err) || strings.Contains(err.Error(), "escapes from parent") ||
				strings.Contains(err.Error(), "permission denied") {
				return fmt.Errorf("failed to open file: access denied: %w", err)
			}
			return fmt.Errorf("failed to open file: %w", err)
		}
		f = file
		return nil
	})
	return f, err
}

// whitelistFs wraps a sandboxFs and allows access to specific paths outside
// the workspace when they match any of the provided patterns.
type whitelistFs struct {
	sandbox  *sandboxFs
	host     hostFs
	patterns []*regexp.Regexp
}

func (w *whitelistFs) matches(path string) bool {
	return isAllowedPath(path, w.patterns)
}

func (w *whitelistFs) ReadFile(path string) ([]byte, error) {
	if w.matches(path) {
		return w.host.ReadFile(path)
	}
	return w.sandbox.ReadFile(path)
}

func (w *whitelistFs) WriteFile(path string, data []byte) error {
	if w.matches(path) {
		return w.host.WriteFile(path, data)
	}
	return w.sandbox.WriteFile(path, data)
}

func (w *whitelistFs) WriteFileIfUnchanged(path string, expected, data []byte) error {
	if w.matches(path) {
		return w.host.WriteFileIfUnchanged(path, expected, data)
	}
	return w.sandbox.WriteFileIfUnchanged(path, expected, data)
}

func (w *whitelistFs) WriteFileNew(path string, data []byte) error {
	if w.matches(path) {
		return w.host.WriteFileNew(path, data)
	}
	return w.sandbox.WriteFileNew(path, data)
}

func (w *whitelistFs) Stat(path string) (fs.FileInfo, error) {
	if w.matches(path) {
		return w.host.Stat(path)
	}
	return w.sandbox.Stat(path)
}

func (w *whitelistFs) ReadDir(path string) ([]os.DirEntry, error) {
	if w.matches(path) {
		return w.host.ReadDir(path)
	}
	return w.sandbox.ReadDir(path)
}

func (w *whitelistFs) Open(path string) (fs.File, error) {
	if w.matches(path) {
		return w.host.Open(path)
	}
	return w.sandbox.Open(path)
}

func (w *whitelistFs) lockKey(path string) (string, error) {
	if w.matches(path) {
		return w.host.lockKey(path)
	}
	return w.sandbox.lockKey(path)
}

// buildFs returns the appropriate fileSystem implementation based on restriction
// settings and optional path whitelist patterns.
func buildFs(workspace string, restrict bool, patterns []*regexp.Regexp) fileSystem {
	if !restrict {
		return &hostFs{}
	}
	sandbox := &sandboxFs{workspace: workspace}
	if len(patterns) > 0 {
		return &whitelistFs{sandbox: sandbox, patterns: patterns}
	}
	return sandbox
}

func normalizeRootRelPath(relPath string) string {
	return normalizeRootRelPathForSeparator(relPath, os.PathSeparator)
}

func normalizeRootRelPathForSeparator(relPath string, sep rune) string {
	if sep == '\\' {
		return strings.ReplaceAll(relPath, `\`, `/`)
	}
	return relPath
}

// Helper to get a safe relative path for os.Root usage
func getSafeRelPath(workspace, path string) (string, error) {
	if workspace == "" {
		return "", fmt.Errorf("workspace is not defined")
	}

	rel := filepath.Clean(path)
	if filepath.IsAbs(rel) {
		var err error
		rel, err = filepath.Rel(workspace, rel)
		if err != nil {
			return "", fmt.Errorf("failed to calculate relative path: %w", err)
		}
	}

	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("path escapes workspace: %s", path)
	}

	return rel, nil
}
