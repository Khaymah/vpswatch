package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/store"
)

func TestResolveUnseen_ClosesFindingsOfGroupsGoneLongerThanGrace(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	a := &agent{store: st}
	t0 := time.Unix(1764600000, 0)
	crash := []model.Finding{{Rule: "crash_loop", Verdict: model.VerdictUnstable}}
	for _, key := range []string{"vpswatch-update.service", "flaky.service", "api.service"} {
		if err := st.SyncFindings(ctx, key, crash, t0); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SyncFindings(ctx, "flaky.service", crash, t0.Add(20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	now := t0.Add(30 * time.Minute)
	open, err := st.Findings(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	kept := a.resolveUnseen(ctx, open, map[string]bool{"api.service": true}, now)
	got := map[string]bool{}
	for _, f := range kept {
		got[f.GroupKey] = true
	}
	if len(kept) != 2 || !got["api.service"] || !got["flaky.service"] {
		t.Fatalf("kept %+v", kept)
	}
	open, _ = st.Findings(ctx, false)
	for _, f := range open {
		if f.GroupKey == "vpswatch-update.service" {
			t.Fatalf("finding of a group gone for 30m is still open: %+v", f)
		}
	}
}
