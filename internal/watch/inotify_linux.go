//go:build linux

package watch

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"
)

const mask = syscall.IN_CLOSE_WRITE | syscall.IN_ATTRIB | syscall.IN_CREATE | syscall.IN_DELETE |
	syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_DELETE_SELF | syscall.IN_ONLYDIR

const headerLen = syscall.SizeofInotifyEvent

type inotify struct {
	fd        int
	dirs      map[int32]string
	max       int
	warnedMax bool
	warnedErr bool
}

func (w Watcher) listen(ctx context.Context, add func(string, string)) error {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return fmt.Errorf("watch: inotify init: %w", err)
	}
	f := os.NewFile(uintptr(fd), "inotify")
	stop := context.AfterFunc(ctx, func() { _ = f.Close() })
	defer stop()
	in := &inotify{fd: fd, dirs: map[int32]string{}, max: w.MaxWatches}
	for _, p := range w.Paths {
		in.addTree(filepath.Join(w.Root, p))
	}
	if len(in.dirs) == 0 {
		_ = f.Close()
		return ErrNoPaths
	}
	buf := make([]byte, 64*1024)
	for {
		n, err := f.Read(buf)
		if err != nil {
			_ = f.Close()
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("watch: read: %w", err)
		}
		in.parse(buf[:n], func(full, op string, isDir bool) {
			if op == OpOverflow {
				for _, p := range w.Paths {
					add(p, OpOverflow)
				}
				return
			}
			if isDir && op == OpCreated {
				in.addTree(full)
			}
			add(w.display(full), op)
		})
	}
}

func (in *inotify) addTree(root string) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if len(in.dirs) >= in.max {
			if !in.warnedMax {
				slog.Warn("watch limit reached, deeper directories are not watched", "max_watches", in.max)
				in.warnedMax = true
			}
			return filepath.SkipAll
		}
		wd, err := syscall.InotifyAddWatch(in.fd, p, mask)
		if err != nil {
			if !in.warnedErr {
				slog.Warn("cannot watch directory, changes under it are not reported", "path", p, "err", err)
				in.warnedErr = true
			}
			if errors.Is(err, syscall.ENOSPC) {
				return filepath.SkipAll
			}
			return nil
		}
		in.dirs[int32(wd)] = p
		return nil
	})
}

func (in *inotify) parse(b []byte, emit func(string, string, bool)) {
	for len(b) >= headerLen {
		wd := int32(binary.NativeEndian.Uint32(b[0:4]))
		m := binary.NativeEndian.Uint32(b[4:8])
		nameLen := int(binary.NativeEndian.Uint32(b[12:16]))
		if headerLen+nameLen > len(b) {
			return
		}
		name := string(trimNul(b[headerLen : headerLen+nameLen]))
		b = b[headerLen+nameLen:]
		if m&syscall.IN_Q_OVERFLOW != 0 {
			emit("", OpOverflow, false)
			continue
		}
		dir, ok := in.dirs[wd]
		if !ok {
			continue
		}
		if m&syscall.IN_IGNORED != 0 {
			delete(in.dirs, wd)
			continue
		}
		full := dir
		if name != "" {
			full = filepath.Join(dir, name)
		}
		if op := opOf(m); op != "" {
			emit(full, op, m&syscall.IN_ISDIR != 0)
		}
	}
}

func opOf(m uint32) string {
	switch {
	case m&(syscall.IN_CREATE|syscall.IN_MOVED_TO) != 0:
		return OpCreated
	case m&(syscall.IN_DELETE|syscall.IN_DELETE_SELF) != 0:
		return OpDeleted
	case m&syscall.IN_MOVED_FROM != 0:
		return OpMoved
	case m&syscall.IN_CLOSE_WRITE != 0:
		return OpModified
	case m&syscall.IN_ATTRIB != 0:
		return OpAttrib
	}
	return ""
}

func trimNul(b []byte) []byte {
	for i, c := range b {
		if c == 0 {
			return b[:i]
		}
	}
	return b
}
