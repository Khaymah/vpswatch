//go:build linux

package accesslog

import (
	"io/fs"
	"syscall"
)

func idOf(fi fs.FileInfo) fileID {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return fileID{dev: st.Dev, ino: st.Ino}
	}
	return fileID{}
}
