package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
)

const dirBatch = 512

type Limits struct {
	MaxEntries   int
	TotalEntries int
	MaxDepth     int
	CPUShare     float64
}

func DefaultLimits() Limits {
	return Limits{MaxEntries: 200_000, TotalEntries: 1_000_000, MaxDepth: 32, CPUShare: 0.1}
}

type pacer struct {
	ratio float64
	since time.Time
	sleep func(time.Duration)
}

func newPacer(share float64) *pacer {
	if share <= 0 || share >= 1 {
		return nil
	}
	return &pacer{ratio: 1/share - 1, since: time.Now(), sleep: time.Sleep}
}

func (p *pacer) rest(ctx context.Context) {
	if p == nil {
		return
	}
	busy := time.Since(p.since)
	pause := time.Duration(float64(busy) * p.ratio)
	if pause > 0 {
		t := time.NewTimer(pause)
		select {
		case <-ctx.Done():
		case <-t.C:
		}
		t.Stop()
	}
	p.since = time.Now()
}

type FileHit struct {
	Path  string
	Size  uint64
	ModAt time.Time
	Dev   uint64
	Ino   uint64
}

type Summary struct {
	Bytes      uint64
	Files      int
	NewestMod  time.Time
	LastAccess time.Time
	Truncated  bool
	entries    int
}

type WalkSpec struct {
	Root   string
	Skip   map[string]bool
	OnFile func(FileHit)
	OnDir  func(p string, bytes uint64)
}

type walker struct {
	pace   *pacer
	ctx    context.Context
	fsys   FS
	limits Limits
	spec   WalkSpec
	dev    uint64
	hasDev bool
	sum    *Summary
}

func Walk(ctx context.Context, fsys FS, limits Limits, spec WalkSpec) Summary {
	var s Summary
	w := walker{ctx: ctx, fsys: fsys, limits: limits, spec: spec, sum: &s, pace: newPacer(limits.CPUShare)}
	if fi, err := fsys.Stat(strings.TrimPrefix(spec.Root, "/")); err == nil {
		w.dev, _, w.hasDev = fileID(fi)
	}
	w.dir(spec.Root, 0)
	return s
}

func (w *walker) stop() bool {
	if w.ctx.Err() != nil || w.sum.entries >= w.limits.MaxEntries {
		w.sum.Truncated = true
		return true
	}
	return false
}

func (w *walker) dir(p string, depth int) uint64 {
	if depth > w.limits.MaxDepth {
		w.sum.Truncated = true
		return 0
	}
	d, err := w.fsys.OpenDir(strings.TrimPrefix(p, "/"))
	if err != nil {
		return 0
	}
	defer func() { _ = d.Close() }()
	var total uint64
	for {
		if w.stop() {
			return total
		}
		entries, err := d.ReadDir(dirBatch)
		w.pace.rest(w.ctx)
		for _, e := range entries {
			if w.stop() {
				return total
			}
			w.sum.entries++
			total += w.entry(path.Join(p, e.Name()), e, depth)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				w.sum.Truncated = true
			}
			return total
		}
	}
}

func (w *walker) entry(child string, e fs.DirEntry, depth int) uint64 {
	if e.Type()&fs.ModeSymlink != 0 {
		return 0
	}
	if e.IsDir() {
		if !usable(child) || w.spec.Skip[child] || !w.sameDev(e) {
			return 0
		}
		sub := w.dir(child, depth+1)
		if w.spec.OnDir != nil {
			w.spec.OnDir(child, sub)
		}
		return sub
	}
	if !e.Type().IsRegular() {
		return 0
	}
	fi, err := e.Info()
	if err != nil {
		return 0
	}
	size := uint64(fi.Size())
	w.sum.Bytes += size
	w.sum.Files++
	if mt := fi.ModTime(); mt.After(w.sum.NewestMod) {
		w.sum.NewestMod = mt
	}
	if at := accessTime(fi); at.After(w.sum.LastAccess) {
		w.sum.LastAccess = at
	}
	if w.spec.OnFile != nil {
		dev, ino, _ := fileID(fi)
		w.spec.OnFile(FileHit{Path: child, Size: size, ModAt: fi.ModTime(), Dev: dev, Ino: ino})
	}
	return size
}

func (w *walker) sameDev(e fs.DirEntry) bool {
	if !w.hasDev {
		return true
	}
	fi, err := e.Info()
	if err != nil {
		return false
	}
	dev, _, ok := fileID(fi)
	return !ok || dev == w.dev
}
