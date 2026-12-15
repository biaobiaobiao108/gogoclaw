//go:build !windows

package fileutil

import "os"

// ReadFileShared reads a file that may be replaced concurrently. It fails
// with ErrReadFileTooLarge when the file is longer than limit; a
// non-positive limit disables the check.
func ReadFileShared(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readSharedLimited(file, limit)
}
