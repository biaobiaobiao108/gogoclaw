package fstools

import (
	"errors"
	"hash/fnv"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const MaxReadFileSize = 64 * 1024 // 64KB limit to avoid context overflow

const DefaultMaxEditFileSize int64 = 16 * 1024 * 1024

var ErrFileChanged = errors.New("file changed since it was read; reread it before retrying")

const fileMutationLockCount = 64

var fileMutationLocks [fileMutationLockCount]sync.Mutex

func lockFileMutation(sysFs fileSystem, path string) func() {
	key, err := sysFs.lockKey(path)
	if err != nil {
		key = path
	}
	key = filepath.Clean(key)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(key))
	lock := &fileMutationLocks[hash.Sum64()%fileMutationLockCount]
	lock.Lock()
	return lock.Unlock
}
