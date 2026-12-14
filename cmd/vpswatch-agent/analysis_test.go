package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/live"
	"github.com/Khaymah/vpswatch/internal/model"
)

func TestDetectChanges_RestartDeployAndPackages(t *testing.T) {
	root := t.TempDir()
	write := func(rel string, at time.Time) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(full, at, at); err != nil {
			t.Fatal(err)
		}
	}
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	write("srv/shop/.git/ORIG_HEAD", t0)
	write("var/lib/dpkg/status", t0)
	cfg := config.Default()
	cfg.Agent.ProcRoot = root
	a := &agent{cfg: cfg, view: live.New(10, 10), eventCh: make(chan model.Event, 16)}
	apps := []model.App{{ID: "pm2:shop", Name: "shop", Dir: "/srv/shop", GroupKeys: []string{"pm2:shop"}}, {ID: "unit:nginx.service", Name: "nginx", System: true, GroupKeys: []string{"nginx.service"}}}
	snap := func(pid int32) model.Snapshot {
		return model.Snapshot{Groups: []model.Group{{Key: "pm2:shop", Procs: []model.ProcKey{{PID: pid, StartTime: uint64(pid)}, {PID: pid + 1, StartTime: uint64(pid) + 5}}}}}
	}
	a.detectChanges(t0.Add(time.Minute), apps, snap(100))
	a.detectChanges(t0.Add(2*time.Minute), apps, snap(100))
	if len(a.eventCh) != 0 {
		t.Fatalf("the first passes emitted %d events", len(a.eventCh))
	}
	write("srv/shop/.git/ORIG_HEAD", t0.Add(3*time.Minute))
	write("var/lib/dpkg/status", t0.Add(3*time.Minute))
	a.detectChanges(t0.Add(4*time.Minute), apps, snap(200))
	got := map[string]model.Event{}
	for len(a.eventCh) > 0 {
		e := <-a.eventCh
		got[e.Kind] = e
	}
	if len(got) != 3 || got[model.EventAppRestarted].GroupKey != "pm2:shop" || got[model.EventAppDeployed].Text.AR == "" || !got[model.EventAppDeployed].At.Equal(t0.Add(3*time.Minute)) || got[model.EventPackagesChanged].Kind == "" {
		t.Fatalf("events %+v", got)
	}
	a.detectChanges(t0.Add(5*time.Minute), apps, snap(200))
	if len(a.eventCh) != 0 {
		t.Errorf("an unchanged pass emitted %d events", len(a.eventCh))
	}
}
