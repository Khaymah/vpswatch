//go:build unix

package applog

import (
	"errors"
	"io"
	"os"
	"syscall"

	"github.com/Khaymah/vpswatch/internal/model"
)

func Errors(path, source string, ownerUID uint32) ([]model.LogErrorGroup, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.Mode().IsRegular() || st.Uid != ownerUID {
		return nil, errors.New("applog: the log is not a regular file owned by the app's user")
	}
	if fi.Size() > tailBytes {
		if _, err := f.Seek(fi.Size()-tailBytes, io.SeekStart); err != nil {
			return nil, err
		}
	}
	groups := Group(io.LimitReader(f, tailBytes), source)
	for i := range groups {
		groups[i].LastAt = fi.ModTime()
	}
	return groups, nil
}
