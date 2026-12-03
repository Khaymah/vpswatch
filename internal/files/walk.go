package files

import (
	"io/fs"
	"path"
	"strings"
	"time"
)

type Limits struct {
	MaxEntries int
	MaxDepth   int
}

func DefaultLimits() Limits { return Limits{MaxEntries: 200_000, MaxDepth: 32} }

type FileHit struct {
	Path    string
	Size    uint64
	ModAt   time.Time
	Sibling map[string]bool
}

type Summary struct {
	Bytes      uint64
	Files      int
	NewestMod  time.Time
	LastAccess time.Time
	Truncated  bool
	entries    int
}

type walker struct {
	fsys   FS
	limits Limits
	onFile func(FileHit)
	onDir  func(p string, bytes uint64)
	sum    *Summary
}

func Walk(fsys FS, root string, limits Limits, onFile func(FileHit), onDir func(string, uint64)) Summary {
	var s Summary
	w := walker{fsys: fsys, limits: limits, onFile: onFile, onDir: onDir, sum: &s}
	w.dir(root, 0)
	return s
}

func (w *walker) dir(p string, depth int) uint64 {
	if depth > w.limits.MaxDepth {
		w.sum.Truncated = true
		return 0
	}
	entries, err := w.fsys.ReadDir(strings.TrimPrefix(p, "/"))
	if err != nil {
		return 0
	}
	var names map[string]bool
	var total uint64
	for _, e := range entries {
		if w.sum.entries >= w.limits.MaxEntries {
			w.sum.Truncated = true
			return total
		}
		w.sum.entries++
		child := path.Join(p, e.Name())
		if e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		if e.IsDir() {
			if !usable(child) {
				continue
			}
			sub := w.dir(child, depth+1)
			total += sub
			if w.onDir != nil {
				w.onDir(child, sub)
			}
			continue
		}
		if !e.Type().IsRegular() {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		size := uint64(fi.Size())
		total += size
		w.sum.Bytes += size
		w.sum.Files++
		if mt := fi.ModTime(); mt.After(w.sum.NewestMod) {
			w.sum.NewestMod = mt
		}
		if at := accessTime(fi); at.After(w.sum.LastAccess) {
			w.sum.LastAccess = at
		}
		if w.onFile != nil {
			if names == nil {
				names = make(map[string]bool, len(entries))
				for _, n := range entries {
					names[n.Name()] = true
				}
			}
			w.onFile(FileHit{Path: child, Size: size, ModAt: fi.ModTime(), Sibling: names})
		}
	}
	return total
}
