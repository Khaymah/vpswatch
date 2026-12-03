package collect

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type FDKinds struct {
	Sockets int
	Files   int
	Pipes   int
	Other   int
}

func ReadFDKinds(procRoot string, pid int32, limit int) (FDKinds, bool) {
	dir := filepath.Join(procRoot, "proc", strconv.Itoa(int(pid)), "fd")
	d, err := os.Open(dir)
	if err != nil {
		return FDKinds{}, false
	}
	defer func() { _ = d.Close() }()
	names, _ := d.Readdirnames(limit)
	var k FDKinds
	for _, n := range names {
		target, err := os.Readlink(filepath.Join(dir, n))
		switch {
		case err != nil:
		case strings.HasPrefix(target, "socket:"):
			k.Sockets++
		case strings.HasPrefix(target, "pipe:"):
			k.Pipes++
		case strings.HasPrefix(target, "/"):
			k.Files++
		default:
			k.Other++
		}
	}
	return k, len(names) > 0
}
