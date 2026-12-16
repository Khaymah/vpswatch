package collect

import (
	"errors"
	"io"
	"os"
)

type hotFiles struct {
	src   DirSource
	files map[string]*os.File
	used  map[string]bool
	buf   []byte
}

func newHotFiles(src Source) *hotFiles {
	ds, ok := src.(DirSource)
	if !ok {
		return nil
	}
	return &hotFiles{src: ds, files: map[string]*os.File{}, used: map[string]bool{}, buf: make([]byte, 4096)}
}

func (h *hotFiles) read(src Source, name string) ([]byte, error) {
	if h == nil {
		return src.ReadFile(name)
	}
	h.used[name] = true
	if f, ok := h.files[name]; ok {
		if b, err := h.readAt(f); err == nil {
			return b, nil
		}
		_ = f.Close()
		delete(h.files, name)
	}
	f, err := os.Open(h.src.path(name))
	if err != nil {
		return nil, err
	}
	b, err := h.readAt(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	h.files[name] = f
	return b, nil
}

func (h *hotFiles) readAt(f *os.File) ([]byte, error) {
	for {
		n, err := f.ReadAt(h.buf, 0)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		if n == 0 {
			return nil, io.ErrUnexpectedEOF
		}
		if n < len(h.buf) {
			return h.buf[:n], nil
		}
		h.buf = make([]byte, 2*len(h.buf))
	}
}

func (h *hotFiles) sweep() {
	if h == nil {
		return
	}
	for name, f := range h.files {
		if !h.used[name] {
			_ = f.Close()
			delete(h.files, name)
		}
	}
	clear(h.used)
}
