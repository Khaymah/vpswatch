package accesslog

import (
	"bufio"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	bootstrapBytes = 4 << 20
	maxPerPass     = 8 << 20
	maxLine        = 64 << 10
)

type fileState struct {
	offset  int64
	id      fileID
	stats   *Stats
	seen    bool
	midLine bool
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
	f, err := openLog(filepath.Join(t.root, p))
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return
	}
	id := idOf(fi)
	now := time.Now()
	t.mu.Lock()
	first := !st.seen
	if first || id != st.id || fi.Size() < st.offset {
		st.id, st.seen = id, true
		st.offset = max(0, fi.Size()-bootstrapBytes)
		st.midLine = st.offset > 0
	}
	if fi.Size()-st.offset > maxPerPass {
		st.offset = fi.Size() - maxPerPass
		st.midLine = true
	}
	offset, midLine := st.offset, st.midLine
	t.mu.Unlock()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return
	}
	read, midLine := scan(io.LimitReader(f, maxPerPass), midLine, func(h Hit) {
		t.mu.Lock()
		st.stats.add(h, now)
		t.mu.Unlock()
	})
	t.mu.Lock()
	st.offset, st.midLine = offset+read, midLine
	if first && st.stats.LastRequestAt.IsZero() && fi.Size() > 0 {
		st.stats.LastRequestAt = fi.ModTime()
	}
	t.mu.Unlock()
}

func scan(r io.Reader, skip bool, fn func(Hit)) (int64, bool) {
	br := bufio.NewReaderSize(r, maxLine)
	var read int64
	for {
		line, err := br.ReadSlice('\n')
		switch {
		case err == nil:
			read += int64(len(line))
			if skip {
				skip = false
				continue
			}
			if h, ok := ParseLine(string(line)); ok {
				fn(h)
			}
		case errors.Is(err, bufio.ErrBufferFull):
			read += int64(len(line))
			skip = true
		case skip:
			return read + int64(len(line)), true
		default:
			return read, false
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

func (t *Tailer) Hourly(p string, now time.Time) []model.HourTraffic {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.files[p]
	if st == nil || !st.seen {
		return nil
	}
	return st.stats.Hourly(now)
}
