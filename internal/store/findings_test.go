package store

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestStore_SyncFindings_UpsertAndResolve(t *testing.T) {
	s := openTest(t)
	now := time.Unix(1764600000, 0)
	leak := model.Finding{Rule: "memory_leak", Verdict: model.VerdictLeaking, Evidence: model.Text{AR: "أ", EN: "a"}}
	spin := model.Finding{Rule: "cpu_spin", Verdict: model.VerdictWasteful, Evidence: model.Text{EN: "b"}}
	if err := s.SyncFindings(ctx, "api.service", []model.Finding{leak, spin}, now); err != nil {
		t.Fatal(err)
	}
	leak.Evidence = model.Text{AR: "أ2", EN: "a2"}
	if err := s.SyncFindings(ctx, "api.service", []model.Finding{leak}, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	open, err := s.Findings(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0].Evidence != (model.Text{AR: "أ2", EN: "a2"}) || !open[0].FirstSeen.Equal(now) || !open[0].LastSeen.Equal(now.Add(time.Hour)) {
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

func TestStore_Findings_RowFromBeforeArabicText(t *testing.T) {
	s := openTest(t)
	_, err := s.db.ExecContext(ctx, `INSERT INTO findings (group_key, rule, verdict, evidence, advice, first_seen, last_seen, resolved) VALUES ('old.service', 'memory_leak', 'leaking', 'grew', 'fix it', 1, 2, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.Findings(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Evidence != (model.Text{EN: "grew"}) || all[0].Advice != (model.Text{EN: "fix it"}) {
		t.Fatalf("old row %+v", all)
	}
}
