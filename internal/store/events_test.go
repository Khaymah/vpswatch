package store

import (
	"context"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestStore_PathSizes_OldestInWindow(t *testing.T) {
	s := openTest(t)
	now := time.Unix(1764600000, 0)
	for i, b := range []uint64{100, 150, 300} {
		at := now.Add(time.Duration(i-8) * 24 * time.Hour)
		if err := s.SavePathSizes(ctx, at, []model.PathUsage{{Path: "/srv", Bytes: b}, {Path: "/skip", Bytes: 1, Truncated: true}}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.PathSizesBetween(ctx, now.Add(-8*24*time.Hour), now.Add(-6*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got["/srv"] != 100 || len(got) != 1 {
		t.Errorf("got %v", got)
	}
}

func TestStore_Events_NewestFirst(t *testing.T) {
	s := openTest(t)
	now := time.Unix(1764600000, 0)
	var evs []model.Event
	for i := 0; i < 3; i++ {
		evs = append(evs, model.Event{At: now.Add(time.Duration(i) * time.Second), Kind: model.EventFileChanged, Severity: "info", Path: "/etc/x"})
	}
	if err := s.InsertEvents(ctx, evs); err != nil || evs[2].ID == 0 {
		t.Fatal(err, evs)
	}
	got, err := s.Events(ctx, now, 2)
	if err != nil || len(got) != 2 || !got[0].At.Equal(now.Add(2*time.Second)) {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestStore_LastEvent(t *testing.T) {
	s := openTest(t)
	if _, ok, err := s.LastEvent(ctx, model.EventAgentStarted); ok || err != nil {
		t.Fatalf("empty store: %v %v", ok, err)
	}
	now := time.Unix(1764600000, 0)
	_ = s.InsertEvents(ctx, []model.Event{{At: now, Kind: model.EventAgentStarted, Detail: "agent v1 started"}, {At: now, Kind: model.EventAgentStarted, Detail: "agent v2 started"}})
	if e, ok, _ := s.LastEvent(ctx, model.EventAgentStarted); !ok || e.Detail != "agent v2 started" {
		t.Errorf("got %+v", e)
	}
}

func TestStore_ReportQueries(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	day := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	rows := []TrafficDay{{Day: day, LogPath: "/logs/a.log", Requests: 100, Bots: 10, Errors5xx: 1}, {Day: day.Add(24 * time.Hour), LogPath: "/logs/a.log", Requests: 50}, {Day: day, LogPath: "/logs/b.log", Requests: 7}}
	if err := s.SaveTrafficDays(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTrafficDays(ctx, []TrafficDay{{Day: day, LogPath: "/logs/a.log", Requests: 120, Bots: 5}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.TrafficTotals(ctx, day, day.Add(48*time.Hour))
	if err != nil || got["/logs/a.log"].Requests != 170 || got["/logs/a.log"].Bots != 10 || got["/logs/b.log"].Requests != 7 {
		t.Fatalf("totals %+v %v", got, err)
	}
	if err := s.PruneTrafficDays(ctx, day.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.TrafficTotals(ctx, day, day.Add(48*time.Hour)); got["/logs/a.log"].Requests != 50 || len(got) != 1 {
		t.Errorf("after prune %+v", got)
	}
	if err := s.InsertEvents(ctx, []model.Event{{At: day, Kind: "a"}, {At: day, Kind: "a"}, {At: day, Kind: "b"}, {At: day.Add(-72 * time.Hour), Kind: "a"}}); err != nil {
		t.Fatal(err)
	}
	counts, err := s.EventCounts(ctx, day.Add(-time.Hour), day.Add(time.Hour))
	if err != nil || counts["a"] != 2 || counts["b"] != 1 {
		t.Errorf("counts %+v %v", counts, err)
	}
	if avg, err := s.GroupAverages(ctx, day, day.Add(time.Hour)); err != nil || len(avg) != 0 {
		t.Errorf("averages on an empty store: %+v %v", avg, err)
	}
}

func TestStore_Migration8_FixesIncidentCauseText(t *testing.T) {
	s := openTest(t)
	body, err := migrationsFS.ReadFile("migrations/008_fix_incident_cause_text.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO events (at, kind, severity, group_key, path, detail, text_ar, text_en) VALUES (1, 'incident_opened', 'warning', '', '', 'incident 1', ?, 'x')`, "بدأ ارتفاع في \x02، وبلغ 99%"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, string(body)); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := s.db.QueryRowContext(ctx, `SELECT text_ar FROM events`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "بدأ ارتفاع في انتظار القرص، وبلغ 99%" {
		t.Errorf("got %q", got)
	}
}

func TestStore_EventsBetween_ReachesAnOldWindowPastNewerRows(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	old := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	evs := []model.Event{{At: old, Kind: "unit_failed"}}
	for i := 0; i < 5; i++ {
		evs = append(evs, model.Event{At: old.Add(time.Duration(i+1) * time.Hour), Kind: "noise"})
	}
	if err := s.InsertEvents(ctx, evs); err != nil {
		t.Fatal(err)
	}
	got, err := s.EventsBetween(ctx, old, old.Add(time.Minute), 2)
	if err != nil || len(got) != 1 || got[0].Kind != "unit_failed" {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestStore_EventsOfKind_SkipsOtherKinds(t *testing.T) {
	s := openTest(t)
	now := time.Unix(1764600000, 0)
	evs := []model.Event{{At: now.Add(-2 * time.Hour), Kind: model.EventActionRun, Detail: "old"}, {At: now, Kind: model.EventActionRun, Detail: "run=a"}}
	for i := 0; i < 20; i++ {
		evs = append(evs, model.Event{At: now.Add(time.Duration(i) * time.Second), Kind: model.EventFileChanged})
	}
	if err := s.InsertEvents(ctx, evs); err != nil {
		t.Fatal(err)
	}
	got, err := s.EventsOfKind(ctx, model.EventActionRun, now.Add(-time.Hour), 5)
	if err != nil || len(got) != 1 || got[0].Detail != "run=a" {
		t.Fatalf("got %+v %v", got, err)
	}
}
