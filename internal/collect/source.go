package collect

import (
	"errors"
	"fmt"
	"io/fs"
	"syscall"

	"github.com/prometheus/procfs"
)

type Source struct {
	proc       procfs.FS
	cgroupRoot string
}

func NewSource(procRoot, cgroupRoot string) (Source, error) {
	pfs, err := procfs.NewFS(procRoot)
	if err != nil {
		return Source{}, fmt.Errorf("collect: open proc %s: %w", procRoot, err)
	}
	return Source{proc: pfs, cgroupRoot: cgroupRoot}, nil
}

func isGone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}
