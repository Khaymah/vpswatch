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
	s := Walk(DirFS(root), "/d", Limits{MaxEntries: 3, MaxDepth: 5}, nil, nil)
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
	got := Owners(DirFS(t.TempDir()), nil, units, vhosts)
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
	for _, w := range DeletedOpen(DirFS("/"), map[int32]string{pid: "me"}) {
		if w.Path == f.Name() && w.GroupKey == "me" && w.Bytes == 2*mib {
			found = true
		}
	}
	if !found {
		t.Error("deleted open file not found")
	}
}

func TestApplyGrowth(t *testing.T) {
	ps := []model.PathUsage{{Path: "/a", Bytes: 300}, {Path: "/b", Bytes: 5}}
	ApplyGrowth(ps, map[string]uint64{"/a": 100})
	if ps[0].GrowthBytes7d != 200 || !ps[0].HasGrowth || ps[1].HasGrowth {
		t.Errorf("got %+v", ps)
	}
}
