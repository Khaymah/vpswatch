package files

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func sparse(t *testing.T, p string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

func wasteByKind(ws []model.Waste) map[string][]model.Waste {
	m := map[string][]model.Waste{}
	for _, w := range ws {
		m[w.Kind] = append(m[w.Kind], w)
	}
	return m
}

func TestAuditor_Run_DetectsWasteAndSizes(t *testing.T) {
	root := t.TempDir()
	sparse(t, filepath.Join(root, "srv/app/logs/app.log"), 150*mib)
	sparse(t, filepath.Join(root, "srv/app/logs/rotated.log"), 150*mib)
	sparse(t, filepath.Join(root, "srv/app/logs/rotated.log.1"), 1)
	sparse(t, filepath.Join(root, "srv/app/db.sql.gz"), 60*mib)
	sparse(t, filepath.Join(root, "srv/app/copy/db.sql.gz"), 60*mib)
	sparse(t, filepath.Join(root, "srv/app/node_modules/big/index.js"), 120*mib)
	sparse(t, filepath.Join(root, "srv/app/node_modules/big/node_modules/x.js"), 10)
	if err := os.MkdirAll(filepath.Join(root, "proc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "proc/mounts"), []byte("/dev/vda1 / ext4 rw,noatime 0 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	owners := []model.PathOwner{{Path: "/srv/app", GroupKey: "app.service", Source: "working_dir"}}
	a := Auditor{FS: DirFS(root), Limits: DefaultLimits()}
	audit := a.Run(context.Background(), owners, nil, time.Unix(1764600000, 0))
	if len(audit.Paths) != 1 || audit.Paths[0].Files != 7 || audit.Paths[0].AtimeMode != "noatime" {
		t.Fatalf("paths %+v", audit.Paths)
	}
	w := wasteByKind(audit.Waste)
	if len(w[WasteUnrotatedLog]) != 1 || !strings.HasSuffix(w[WasteUnrotatedLog][0].Path, "/app.log") {
		t.Errorf("unrotated %+v", w[WasteUnrotatedLog])
	}
	if len(w[WasteBackup]) != 2 || len(w[WasteDuplicate]) == 0 {
		t.Errorf("backups %+v dups %+v", w[WasteBackup], w[WasteDuplicate])
	}
	if len(w[WasteNodeModules]) != 1 || w[WasteNodeModules][0].GroupKey != "app.service" {
		t.Errorf("node_modules %+v", w[WasteNodeModules])
	}
	if audit.ReclaimableBytes == 0 {
		t.Error("reclaimable is zero")
	}
}

func TestWalk_TruncatesAtLimit(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		sparse(t, filepath.Join(root, "d", string(rune('a'+i))), 1)
	}
	s := Walk(context.Background(), DirFS(root), Limits{MaxEntries: 3, MaxDepth: 5}, WalkSpec{Root: "/d"})
	if !s.Truncated || s.Files != 3 {
		t.Errorf("got %+v", s)
	}
}

func TestAtimeMode_LongestMount(t *testing.T) {
	ms := []mount{{point: "/", options: []string{"rw", "relatime"}}, {point: "/var", options: []string{"rw", "noatime"}}}
	if got := AtimeMode(ms, "/var/log"); got != "noatime" {
		t.Errorf("got %s", got)
	}
	if got := AtimeMode(ms, "/variable"); got != "relatime" {
		t.Errorf("got %s", got)
	}
}

func TestOwners_SkipsSystemPathsAndDedupes(t *testing.T) {
	units := []model.Unit{{Name: "a.service", WorkingDir: "/srv/a"}, {Name: "b.service", WorkingDir: "/"}, {Name: "c.service", WorkingDir: "/usr/lib/c"}}
	vhosts := []model.Vhost{{ServerNames: []string{"x.com"}, Root: "/srv/a"}}
	root := t.TempDir()
	for _, d := range []string{"srv/a", "usr/lib/c", "etc/secret"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "etc"), filepath.Join(root, "srv/link")); err != nil {
		t.Fatal(err)
	}
	units = append(units, model.Unit{Name: "d.service", WorkingDir: "/srv/link/secret"})
	got := Owners(DirFS(root), nil, units, vhosts, nil)
	paths := map[string]string{}
	for _, o := range got {
		paths[o.Path] = o.GroupKey
	}
	if paths["/srv/a"] != "a.service" {
		t.Errorf("got %v", paths)
	}
	if _, ok := paths["/"]; ok {
		t.Error("root accepted")
	}
	if _, ok := paths["/usr/lib/c"]; ok {
		t.Error("system path accepted")
	}
	for p := range paths {
		if strings.Contains(p, "link") || strings.HasPrefix(p, "/etc") {
			t.Errorf("symlink into /etc accepted: %s", p)
		}
	}
}

func TestDeletedOpen_FindsOwnHeldFile(t *testing.T) {
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		t.Skip("no /proc")
	}
	f, err := os.CreateTemp(t.TempDir(), "held")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := f.Truncate(2 * mib); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(f.Name())
	pid := int32(os.Getpid())
	found := false
	for _, w := range DeletedOpen(context.Background(), DirFS("/"), map[int32]string{pid: "me"}) {
		if w.Path == f.Name() && w.GroupKey == "me" && w.Bytes == 2*mib {
			found = true
		}
	}
	if !found {
		t.Error("deleted open file not found")
	}
}

func TestApplyGrowth(t *testing.T) {
	ps := []model.PathUsage{{Path: "/a", Bytes: 300}, {Path: "/b", Bytes: 5}, {Path: "/c", Bytes: 1, Truncated: true}}
	ApplyGrowth(ps, map[string]uint64{"/a": 100, "/c": 900})
	if ps[0].GrowthBytes7d != 200 || !ps[0].HasGrowth || ps[1].HasGrowth || ps[2].HasGrowth {
		t.Errorf("got %+v", ps)
	}
}

func TestDuplicates_IgnoresHardlinks(t *testing.T) {
	root := t.TempDir()
	sparse(t, filepath.Join(root, "a.bin"), 60*mib)
	if err := os.Link(filepath.Join(root, "a.bin"), filepath.Join(root, "b.bin")); err != nil {
		t.Fatal(err)
	}
	var hits []FileHit
	ents, _ := os.ReadDir(root)
	for _, e := range ents {
		fi, _ := e.Info()
		dev, ino, _ := fileID(fi)
		hits = append(hits, FileHit{Path: "/" + e.Name(), Size: uint64(fi.Size()), Dev: dev, Ino: ino})
	}
	if got := Duplicates(context.Background(), DirFS(root), hits); len(got) != 0 {
		t.Errorf("hardlink reported as duplicate: %+v", got)
	}
}

func TestAuditor_Run_NestedOwnersCountedOnce(t *testing.T) {
	root := t.TempDir()
	sparse(t, filepath.Join(root, "var/lib/x"), 10)
	sparse(t, filepath.Join(root, "var/lib/mysql/data"), 100)
	owners := []model.PathOwner{{Path: "/var/lib", Source: "common"}, {Path: "/var/lib/mysql", GroupKey: "mysql.service", Source: "cwd"}}
	audit := Auditor{FS: DirFS(root), Limits: DefaultLimits()}.Run(context.Background(), owners, nil, time.Unix(1, 0))
	got := map[string]uint64{}
	for _, p := range audit.Paths {
		got[p.Path] = p.Bytes
	}
	if got["/var/lib"] != 10 || got["/var/lib/mysql"] != 100 {
		t.Errorf("got %v", got)
	}
}

func TestAuditor_Run_StopsOnCancelledContext(t *testing.T) {
	root := t.TempDir()
	sparse(t, filepath.Join(root, "srv/a/f"), 10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	audit := Auditor{FS: DirFS(root), Limits: DefaultLimits()}.Run(ctx, []model.PathOwner{{Path: "/srv/a"}}, nil, time.Unix(1, 0))
	if len(audit.Errors) == 0 {
		t.Error("expected cancellation error")
	}
}

func TestAuditor_Run_TotalEntryBudget(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 6; i++ {
		sparse(t, filepath.Join(root, "a", string(rune('a'+i))), 1)
		sparse(t, filepath.Join(root, "b", string(rune('a'+i))), 1)
	}
	limits := DefaultLimits()
	limits.TotalEntries, limits.CPUShare = 6, 0
	audit := Auditor{FS: DirFS(root), Limits: limits}.Run(context.Background(), []model.PathOwner{{Path: "/a"}, {Path: "/b"}}, nil, time.Unix(1, 0))
	if len(audit.Paths) != 1 || len(audit.Errors) != 1 || !strings.Contains(audit.Errors[0], "budget") {
		t.Errorf("paths %+v errors %v", audit.Paths, audit.Errors)
	}
}

func TestPacer_SleepsInProportion(t *testing.T) {
	p := newPacer(0.25)
	var slept time.Duration
	p.since = time.Now().Add(-10 * time.Millisecond)
	start := time.Now()
	p.rest(context.Background())
	slept = time.Since(start)
	if slept < 25*time.Millisecond || slept > 200*time.Millisecond {
		t.Errorf("slept %v for 10ms of work at 25%% share", slept)
	}
	if newPacer(0) != nil || newPacer(1) != nil {
		t.Error("pacer should be off at 0 or 1")
	}
}

func TestAuditor_Run_ListsTheBiggestSubfolders(t *testing.T) {
	root := t.TempDir()
	sparse(t, filepath.Join(root, "srv/app/uploads/2026/a.bin"), 300*mib)
	sparse(t, filepath.Join(root, "srv/app/uploads/b.bin"), 50*mib)
	sparse(t, filepath.Join(root, "srv/app/logs/app.log"), 20*mib)
	sparse(t, filepath.Join(root, "srv/app/src/main.js"), 1000)
	sparse(t, filepath.Join(root, "srv/app/index.js"), 5*mib)
	for _, n := range []string{"c1", "c2", "c3", "c4", "c5"} {
		sparse(t, filepath.Join(root, "srv/app", n, "x.bin"), 2*mib)
	}
	audit := Auditor{FS: DirFS(root), Limits: DefaultLimits()}.Run(context.Background(), []model.PathOwner{{Path: "/srv/app", Source: "cwd"}}, nil, time.Unix(1, 0))
	if len(audit.Paths) != 1 {
		t.Fatalf("paths %+v", audit.Paths)
	}
	top := audit.Paths[0].Top
	if len(top) != topSubDirs || top[0].Name != "uploads" || top[0].Bytes != 350*mib || top[1].Name != "logs" || top[1].Bytes != 20*mib {
		t.Errorf("top %+v", top)
	}
	for _, s := range top {
		if s.Name == "src" || s.Name == "2026" {
			t.Errorf("a small or nested folder was listed: %+v", s)
		}
	}
}
