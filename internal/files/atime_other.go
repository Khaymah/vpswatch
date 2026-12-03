//go:build !linux

package files

import (
	"io/fs"
	"time"
)

func accessTime(fs.FileInfo) time.Time { return time.Time{} }
