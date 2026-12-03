//go:build linux

package accesslog

import (
	"io/fs"
	"os"
	"syscall"
)

func idOf(fi fs.FileInfo) fileID {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return fileID{dev: st.Dev, ino: st.Ino}
	}
	return fileID{}
}

func openLog(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
