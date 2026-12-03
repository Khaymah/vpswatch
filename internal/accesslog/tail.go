package accesslog

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	bootstrapBytes = 4 << 20
	maxPerPass     = 8 << 20
	maxLine        = 64 << 10
)

type fileState struct {
	offset int64
	id     fileID
	stats  *Stats
	seen   bool
}

type Tailer struct {
	root  string
	mu    sync.Mutex
	files map[string]*fileState
}

func NewTailer(root string) *Tailer {
	return &Tailer{root: root, files: map[string]*fileState{}}
}

func (t *Tailer) Poll(paths []string) {
	want := map[string]bool{}
	for _, p := range paths {
		if p == "" || want[p] {
			continue
		}
		want[p] = true
		t.poll(p)
	}
	t.mu.Lock()
	for p := range t.files {
		if !want[p] {
			delete(t.files, p)
		}
	}
	t.mu.Unlock()
}

func (t *Tailer) state(p string) *fileState {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.files[p]
	if st == nil {
		st = &fileState{stats: newStats()}
		t.files[p] = st
	}
	return st
}

func (t *Tailer) poll(p string) {
	st := t.state(p)
	f, err := os.Open(filepath.Join(t.root, p))
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return
	}
	id := idOf(fi)
	t.mu.Lock()
	first := !st.seen
	midLine := false
	if first || id != st.id || fi.Size() < st.offset {
		st.id, st.seen = id, true
		st.offset = max(0, fi.Size()-bootstrapBytes)
		midLine = st.offset > 0
	}
	if fi.Size()-st.offset > maxPerPass {
		st.offset = fi.Size() - maxPerPass
		midLine = true
	}
	offset := st.offset
	t.mu.Unlock()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return
	}
	read := scan(io.LimitReader(f, maxPerPass), midLine, func(h Hit) {
		t.mu.Lock()
		st.stats.add(h)
		t.mu.Unlock()
	})
	t.mu.Lock()
	st.offset = offset + read
	if first && st.stats.LastRequestAt.IsZero() && fi.Size() > 0 {
		st.stats.LastRequestAt = fi.ModTime()
	}
	t.mu.Unlock()
}

func scan(r io.Reader, skipFirst bool, fn func(Hit)) int64 {
	br := bufio.NewReaderSize(r, maxLine)
	var read int64
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return read
		}
		read += int64(len(line))
		if skipFirst {
			skipFirst = false
			continue
		}
		if h, ok := ParseLine(line); ok {
			fn(h)
		}
	}
}

func (t *Tailer) Summary(p string, now time.Time, top int) (Summary, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.files[p]
	if st == nil || !st.seen {
		return Summary{}, false
	}
	return st.stats.Summary(now, top), true
}

type fileID struct{ dev, ino uint64 }
