package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/live"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/watch"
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

func TestChangeEvents_SummarisesFloodPerRoot(t *testing.T) {
	at := time.Unix(1764600000, 0)
	var cs []watch.Change
	for i := 0; i < 30; i++ {
		cs = append(cs, watch.Change{Path: fmt.Sprintf("/var/www/app/node_modules/m%d", i), Ops: []string{watch.OpCreated}, At: at})
	}
	cs = append(cs, watch.Change{Path: "/etc/nginx/nginx.conf", Ops: []string{watch.OpModified}, At: at})
	got := changeEvents(cs, []string{"/etc", "/var/www"})
	if len(got) != 2 || got[0].Path != "/var/www" || got[0].Detail != "30 paths changed (created)" || got[1].Path != "/etc" {
		t.Errorf("got %+v", got)
	}
	if few := changeEvents(cs[:3], []string{"/var/www"}); len(few) != 3 || few[0].Path != cs[0].Path {
		t.Errorf("small batch %+v", few)
	}
}

func TestAgent_RunEvents_BatchesInOrder(t *testing.T) {
	a := &agent{view: live.New(10, 10), eventCh: make(chan model.Event, 16)}
	for i := 0; i < 5; i++ {
		a.emit(model.Event{At: time.Unix(int64(i), 0), Kind: model.EventFileChanged})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.runEvents(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for len(a.view.Events(time.Time{}, 10)) < 5 {
		if time.Now().After(deadline) {
			t.Fatal("events not recorded")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPublicConfig_MasksChatID(t *testing.T) {
	c := config.Default()
	c.Alerts.Telegram.ChatID = "12345"
	if got := publicConfig(c); got.Alerts.Telegram.ChatID == "12345" {
		t.Error("chat id leaked")
	}
}

func TestAgent_DiffUnits_IgnoresPartialInventory(t *testing.T) {
	a := &agent{view: live.New(10, 10)}
	now := time.Unix(1764600000, 0)
	a.diffUnits(now, []model.Unit{{Name: "web.service", ActiveState: "failed"}})
	a.diffUnits(now, nil)
	a.diffUnits(now, []model.Unit{{Name: "db.service", ActiveState: "active"}})
	a.diffUnits(now, []model.Unit{{Name: "web.service", ActiveState: "failed"}})
	if got := kinds(a); len(got) != 0 {
		t.Errorf("refired %v", got)
	}
}

func TestOSRelease_PrettyName(t *testing.T) {
	if got := osRelease("NAME=Ubuntu\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n"); got != "Ubuntu 24.04.1 LTS" {
		t.Errorf("got %q", got)
	}
}

func TestFindingSeverity_DiskCriticalIsCritical(t *testing.T) {
	if got := findingSeverity(model.Finding{Rule: "disk_critical", Verdict: model.VerdictStarved}); got != model.SeverityCritical {
		t.Errorf("got %s", got)
	}
}

func TestAgent_Record_UniqueIDsWithoutStore(t *testing.T) {
	a := &agent{view: live.New(10, 10)}
	a.record([]model.Event{{Kind: "a"}, {Kind: "b"}})
	evs := a.view.Events(time.Time{}, 10)
	if len(evs) != 2 || evs[0].ID == 0 || evs[0].ID == evs[1].ID {
		t.Errorf("got %+v", evs)
	}
}

func TestJournalEvents_OnlyNewOOMKillsAndAccounts(t *testing.T) {
	since := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	j := model.JournalState{
		Crashes: []model.KernelCrash{
			{Kind: model.CrashOOM, Process: "node", Count: 2, LastAt: since.Add(time.Minute)},
			{Kind: model.CrashOOM, Process: "old", Count: 1, LastAt: since.Add(-time.Minute)},
			{Kind: model.CrashSegfault, Process: "php", Count: 1, LastAt: since.Add(time.Minute)},
		},
		Accounts: []model.AccountChange{
			{Kind: model.AccountNew, User: "bob", At: since.Add(2 * time.Minute)},
			{Kind: model.AccountAdmin, User: "bob", Group: "sudo", At: since.Add(3 * time.Minute)},
			{Kind: model.AccountNew, User: "before", At: since},
		},
	}
	got := journalEvents(j, since, since)
	if len(got) != 3 || got[0].Kind != model.EventProcessKilled || got[1].Kind != model.EventAccountAdded || got[2].Text.AR == "" || got[2].Text.EN == "" {
		t.Fatalf("got %+v", got)
	}
	for _, e := range got {
		if e.GroupKey == "" || !notifiable[e.Kind] {
			t.Errorf("%s must be notified per process or account, got %+v", e.Kind, e)
		}
	}
	if n := len(journalEvents(j, time.Time{}, time.Time{})); n != 0 {
		t.Errorf("a first or failed read must only seed, got %d events", n)
	}
	next := journalCutoff(since, since.Add(time.Minute), newestAccount(j))
	if n := len(journalEvents(j, time.Time{}, next)); n != 0 {
		t.Errorf("the next cycle repeated %d account events", n)
	}
}
