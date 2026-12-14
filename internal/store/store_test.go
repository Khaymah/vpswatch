package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

var ctx = context.Background()

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "vpswatch.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpen_MigrationsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.db")
	for i := 0; i < 2; i++ {
		s, err := Open(path)
		if err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
		_ = s.Close()
	}
}

func TestStore_Incident_RoundTripAndDangling(t *testing.T) {
	s := openTest(t)
	now := time.Unix(1764600000, 0)
	inc := model.Incident{StartedAt: now, Cause: model.CauseIOWait, PeakCPUPct: 90, Culprits: []model.Culprit{{GroupKey: "db.service", SharePct: 80}}, NewProcs: []model.Proc{{Comm: "dump"}}}
	id, err := s.InsertIncident(ctx, inc, now)
	if err != nil {
		t.Fatal(err)
	}
	inc.ID, inc.AvgCPUPct = id, 70
	if err := s.UpdateIncident(ctx, inc, now.Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	got, err := s.Incident(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsOpen() || got.Cause != model.CauseIOWait || got.AvgCPUPct != 70 || got.Culprits[0].GroupKey != "db.service" || got.NewProcs[0].Comm != "dump" {
		t.Errorf("got %+v", got)
	}
	if err := s.CloseDanglingIncidents(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Incident(ctx, id)
	if !got.EndedAt.Equal(now.Add(5 * time.Second)) {
		t.Errorf("ended %v", got.EndedAt)
	}
	if _, err := s.Incident(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v", err)
	}
	list, err := s.Incidents(ctx, now.Add(-time.Hour), 10)
	if err != nil || len(list) != 1 {
		t.Errorf("list %d %v", len(list), err)
	}
}

func TestStore_RollupAndSeriesResolution(t *testing.T) {
	s := openTest(t)
	base := time.Unix(1764600000, 0).Truncate(time.Hour)
	var b Batch
	for i := 0; i < 180; i++ {
		at := base.Add(time.Duration(i) * time.Second)
		b.Hosts = append(b.Hosts, model.HostPoint{At: at, CPU: model.CPUBreakdown{UserPct: float64(i % 60)}, MaxActivePct: float64(i % 60), MemUsedBytes: 1000, DiskUsedPct: float64(i % 60), NetRxBytesPerSec: 100})
		if i%10 == 0 {
			b.Groups = append(b.Groups, GroupRow{Key: "api.service", Point: model.GroupPoint{At: at, CPUPct: 10, Mem: model.MemBreakdown{AnonBytes: uint64(100 * i)}, ProcCount: 2}})
		}
	}
	if err := s.WriteBatch(ctx, b); err != nil {
		t.Fatal(err)
	}
	if err := s.Rollup(ctx, base.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	pts, res, err := s.HostSeries(ctx, base, base.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if res != ResMinute || len(pts) != 3 {
		t.Fatalf("res=%d points=%d", res, len(pts))
	}
	if pts[0].CPU.UserPct != 29.5 || pts[0].MaxActivePct != 59 || pts[0].DiskUsedPct != 59 || pts[0].NetRxBytesPerSec != 100 {
		t.Errorf("rollup avg/max %+v", pts[0])
	}
	raw, res, _ := s.HostSeries(ctx, base, base.Add(time.Minute))
	if res != ResRaw || len(raw) != 61 {
		t.Errorf("raw res=%d n=%d", res, len(raw))
	}
	gp, _, err := s.GroupSeries(ctx, "api.service", base, base.Add(3*time.Hour))
	if err != nil || len(gp) != 3 || gp[0].Mem.AnonBytes != 2500 || gp[0].ProcCount != 2 {
		t.Errorf("group rollup %+v %v", gp, err)
	}
	keys, _ := s.GroupKeysSince(ctx, base)
	if len(keys) != 1 {
		t.Errorf("keys %v", keys)
	}
}

func TestStore_Prune_DropsOldRaw(t *testing.T) {
	s := openTest(t)
	now := time.Unix(1764600000, 0)
	b := Batch{Hosts: []model.HostPoint{{At: now.Add(-48 * time.Hour)}, {At: now}}}
	if err := s.WriteBatch(ctx, b); err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(ctx, now, DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	pts, _, _ := s.HostSeries(ctx, now.Add(-49*time.Hour), now.Add(-47*time.Hour))
	if len(pts) != 0 {
		t.Errorf("old raw not pruned: %d", len(pts))
	}
}

func TestWriter_Accept_GroupsEveryInterval(t *testing.T) {
	w := NewWriter(nil, DefaultWriterOptions())
	t0 := time.Unix(1764600000, 0)
	for i := 0; i < 25; i++ {
		w.accept(model.Snapshot{At: t0.Add(time.Duration(i) * time.Second), Interval: time.Second, Groups: []model.Group{{Key: "a"}}})
	}
	if len(w.pending.Hosts) != 25 || len(w.pending.Groups) != 3 {
		t.Errorf("hosts=%d groups=%d", len(w.pending.Hosts), len(w.pending.Groups))
	}
}
