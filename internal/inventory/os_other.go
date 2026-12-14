//go:build !unix

package inventory

import (
	"io/fs"
	"os"
)

func openRead(p string) (*os.File, error) { return os.Open(p) }

func uidOf(fs.FileInfo) (uint32, bool) { return 0, false }
