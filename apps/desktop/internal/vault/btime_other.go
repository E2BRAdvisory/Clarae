//go:build !darwin && !windows

package vault

import (
	"io/fs"
	"time"
)

// BirthTime returns the creation time of the file described by info, or the zero time when the
// platform does not report it (Linux without statx, WebAssembly): callers fall back to the
// modification time.
func BirthTime(fs.FileInfo) time.Time { return time.Time{} }
