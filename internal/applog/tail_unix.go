//go:build unix

package applog

import (
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func tail(path string, allow func(st *syscall.Stat_t) bool) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.Mode().IsRegular() || !allow(st) {
		_ = f.Close()
		return nil, nil, errors.New("applog: the log is not a regular file this reader may open")
	}
	if fi.Size() > tailBytes {
		if _, err := f.Seek(fi.Size()-tailBytes, io.SeekStart); err != nil {
			_ = f.Close()
			return nil, nil, err
		}
	}
	return f, fi, nil
}

func Errors(path, source string, ownerUID uint32) ([]model.LogErrorGroup, error) {
	f, fi, err := tail(path, func(st *syscall.Stat_t) bool { return st.Uid == ownerUID })
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	groups := Group(io.LimitReader(f, tailBytes), source)
	for i := range groups {
		groups[i].LastAt = fi.ModTime()
	}
	return groups, nil
}

func SiteErrors(path, source string, now time.Time) ([]model.LogErrorGroup, []model.HourCount, error) {
	if !strings.HasSuffix(path, ".log") {
		return nil, nil, errors.New("applog: a site error log must be a .log file")
	}
	f, _, err := tail(path, func(*syscall.Stat_t) bool { return true })
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	groups, hours := group(io.LimitReader(f, tailBytes), source, nginxLine, now)
	return groups, hours, nil
}

func PHPSlowLog(path string, roots []string, now time.Time) (model.PHPSlow, error) {
	f, fi, err := tail(path, func(*syscall.Stat_t) bool { return true })
	if err != nil {
		return model.PHPSlow{}, err
	}
	defer func() { _ = f.Close() }()
	if fi.Size() > phpSlowTail {
		if _, err := f.Seek(fi.Size()-phpSlowTail, io.SeekStart); err != nil {
			return model.PHPSlow{}, err
		}
	}
	return ParsePHPSlow(io.LimitReader(f, phpSlowTail), now, roots), nil
}
