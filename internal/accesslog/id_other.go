//go:build !linux

package accesslog

import "io/fs"

func idOf(fs.FileInfo) fileID { return fileID{} }
