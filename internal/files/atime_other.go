//go:build !linux

package files

import (
	"io/fs"
	"time"
)

func accessTime(fs.FileInfo) time.Time { return time.Time{} }

func fileID(fs.FileInfo) (dev, ino uint64, ok bool) { return 0, 0, false }
