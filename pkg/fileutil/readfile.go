package fileutil

import (
	"errors"
	"fmt"
	"io"
)

// ErrReadFileTooLarge is returned by ReadFileShared when the file exceeds
// the caller's byte limit.
var ErrReadFileTooLarge = errors.New("fileutil: file exceeds size limit")

// readSharedLimited reads r fully, failing with ErrReadFileTooLarge when the
// content is longer than limit. A non-positive limit means no limit.
func readSharedLimited(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		return io.ReadAll(r)
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: limit %d bytes", ErrReadFileTooLarge, limit)
	}
	return data, nil
}
