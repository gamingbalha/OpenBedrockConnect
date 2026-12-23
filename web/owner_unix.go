//go:build !windows

package web

import (
	"os"
	"syscall"
)

// fileUID returns the owner of a file.
func fileUID(fi os.FileInfo) int { return int(fi.Sys().(*syscall.Stat_t).Uid) }

// FileOwner returns the uid and gid owning path.
func FileOwner(path string) (uid, gid int, err error) {
	fi, err := os.Stat(path)
	if err != nil {
		return -1, -1, err
	}
	st := fi.Sys().(*syscall.Stat_t)
	return int(st.Uid), int(st.Gid), nil
}
