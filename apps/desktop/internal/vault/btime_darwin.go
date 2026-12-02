//go:build darwin

package vault

import (
	"io/fs"
	"syscall"
	"time"
)

// BirthTime returns the creation time of the file described by info, or the zero time when the
// platform does not report it.
func BirthTime(info fs.FileInfo) time.Time {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		return time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
	}
	return time.Time{}
}
