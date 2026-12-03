package files

import (
	"context"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type Auditor struct {
	FS     FS
	Limits Limits
}

func (a Auditor) Run(ctx context.Context, owners []model.PathOwner, groups []model.Group, now time.Time) model.FileAudit {
	start := time.Now()
	audit := model.FileAudit{At: now}
	mounts := readMounts(a.FS)
	ownerOf := func(p string) string {
		best := ""
		bestLen := 0
		for _, o := range owners {
			if o.GroupKey != "" && (p == o.Path || strings.HasPrefix(p, o.Path+"/")) && len(o.Path) > bestLen {
				best, bestLen = o.GroupKey, len(o.Path)
			}
		}
		return best
	}
	var big []FileHit
	seenWaste := map[string]bool{}
	addWaste := func(w model.Waste) {
		if seenWaste[w.Kind+w.Path] {
			return
		}
		seenWaste[w.Kind+w.Path] = true
		if w.GroupKey == "" {
			w.GroupKey = ownerOf(w.Path)
		}
		audit.Waste = append(audit.Waste, w)
	}
	for _, o := range owners {
		if ctx.Err() != nil {
			audit.Errors = append(audit.Errors, "audit cancelled")
			break
		}
		s := Walk(a.FS, o.Path, a.Limits, func(h FileHit) {
			if w, ok := classifyFile(h); ok {
				addWaste(w)
			}
			if h.Size >= duplicateBytes {
				big = append(big, h)
			}
		}, func(dir string, bytes uint64) {
			if path.Base(dir) == "node_modules" && bytes >= nodeModulesBytes && !strings.Contains(path.Dir(dir), "/node_modules") {
				addWaste(model.Waste{Kind: WasteNodeModules, Path: dir, Bytes: bytes, Detail: "dependency tree; safe to remove from builds that are not running, reinstall with the package manager"})
			}
		})
		audit.Paths = append(audit.Paths, model.PathUsage{
			Path: o.Path, GroupKey: o.GroupKey, Source: o.Source, Bytes: s.Bytes, Files: s.Files,
			NewestModAt: s.NewestMod, LastAccessAt: s.LastAccess, AtimeMode: AtimeMode(mounts, o.Path), Truncated: s.Truncated,
		})
	}
	dedup := map[string]FileHit{}
	for _, h := range big {
		dedup[h.Path] = h
	}
	big = big[:0]
	for _, h := range dedup {
		big = append(big, h)
	}
	for _, w := range Duplicates(a.FS, big) {
		addWaste(w)
	}
	pidGroup := map[int32]string{}
	for _, g := range groups {
		for _, k := range g.Procs {
			pidGroup[k.PID] = g.Key
		}
	}
	for _, w := range DeletedOpen(a.FS, pidGroup) {
		addWaste(w)
	}
	for _, w := range audit.Waste {
		audit.ReclaimableBytes += w.Bytes
	}
	sort.Slice(audit.Waste, func(i, j int) bool { return audit.Waste[i].Bytes > audit.Waste[j].Bytes })
	sort.Slice(audit.Paths, func(i, j int) bool { return audit.Paths[i].Bytes > audit.Paths[j].Bytes })
	audit.Duration = time.Since(start)
	return audit
}

func ApplyGrowth(paths []model.PathUsage, weekAgo map[string]uint64) {
	for i := range paths {
		if old, ok := weekAgo[paths[i].Path]; ok {
			paths[i].GrowthBytes7d = int64(paths[i].Bytes) - int64(old)
			paths[i].HasGrowth = true
		}
	}
}
