//go:build !linux

package accesslog

import (
	"io/fs"
	"os"
)

func idOf(fs.FileInfo) fileID { return fileID{} }

func openLog(p string) (*os.File, error) { return os.Open(p) }
