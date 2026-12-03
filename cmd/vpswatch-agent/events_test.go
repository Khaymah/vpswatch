package main

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/live"
	"github.com/Khaymah/vpswatch/internal/model"
)

func kinds(a *agent) []string {
	var out []string
	for _, e := range a.view.Events(time.Time{}, 100) {
		out = append(out, e.Kind+":"+e.GroupKey)
	}
	return out
}

func TestAgent_DiffFindings_SeedsSilentlyThenEmitsChanges(t *testing.T) {
	a := &agent{view: live.New(10, 10)}
	now := time.Unix(1764600000, 0)
	old := model.Finding{GroupKey: "app", Rule: "memory_leak", Verdict: model.VerdictLeaking}
	a.diffFindings(now, []model.Finding{old})
	if got := kinds(a); len(got) != 0 {
		t.Fatalf("seed emitted %v", got)
	}
	a.diffFindings(now, []model.Finding{{GroupKey: "db", Rule: "starved", Verdict: model.VerdictStarved}})
	got := kinds(a)
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	want := map[string]bool{"finding_opened:db": true, "finding_resolved:app": true}
	for _, k := range got {
		if !want[k] {
			t.Errorf("unexpected %s", k)
		}
	}
}

func TestAgent_DiffUnits_EmitsOnTransitionToFailed(t *testing.T) {
	a := &agent{view: live.New(10, 10)}
	now := time.Unix(1764600000, 0)
	a.diffUnits(now, []model.Unit{{Name: "web.service", ActiveState: "failed"}, {Name: "db.service", ActiveState: "active"}})
	a.diffUnits(now, []model.Unit{{Name: "web.service", ActiveState: "failed"}, {Name: "db.service", ActiveState: "failed"}})
	if got := kinds(a); len(got) != 1 || got[0] != "unit_failed:db.service" {
		t.Errorf("got %v", got)
	}
}
