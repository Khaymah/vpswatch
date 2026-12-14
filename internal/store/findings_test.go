package store

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestStore_SyncFindings_UpsertAndResolve(t *testing.T) {
	s := openTest(t)
	now := time.Unix(1764600000, 0)
	leak := model.Finding{Rule: "memory_leak", Verdict: model.VerdictLeaking, Evidence: "a"}
	spin := model.Finding{Rule: "cpu_spin", Verdict: model.VerdictWasteful, Evidence: "b"}
	if err := s.SyncFindings(ctx, "api.service", []model.Finding{leak, spin}, now); err != nil {
		t.Fatal(err)
	}
	leak.Evidence = "a2"
	if err := s.SyncFindings(ctx, "api.service", []model.Finding{leak}, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	open, err := s.Findings(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0].Evidence != "a2" || !open[0].FirstSeen.Equal(now) || !open[0].LastSeen.Equal(now.Add(time.Hour)) {
		t.Fatalf("open %+v", open)
	}
	all, _ := s.Findings(ctx, true)
	if len(all) != 2 {
		t.Errorf("all %d", len(all))
	}
	if err := s.SyncFindings(ctx, "api.service", []model.Finding{spin}, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	open, _ = s.Findings(ctx, false)
	if len(open) != 1 || open[0].Rule != "cpu_spin" {
		t.Errorf("reopened %+v", open)
	}
}
