package live

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestView_History_FiltersSince(t *testing.T) {
	v := New(10, 5)
	t0 := time.Unix(1000, 0)
	for i := 0; i < 5; i++ {
		v.SetSnapshot(model.Snapshot{At: t0.Add(time.Duration(i) * time.Second), Interval: time.Second}, model.MemReport{})
	}
	if got := v.History(t0.Add(3 * time.Second)); len(got) != 2 {
		t.Errorf("got %d points", len(got))
	}
}

func TestView_UpsertIncident_ReplacesByIDNewestFirst(t *testing.T) {
	v := New(1, 2)
	v.UpsertIncident(model.Incident{ID: 1})
	v.UpsertIncident(model.Incident{ID: 2})
	v.UpsertIncident(model.Incident{ID: 1, PeakCPUPct: 90})
	v.UpsertIncident(model.Incident{ID: 3})
	list := v.Incidents()
	if len(list) != 2 || list[0].ID != 3 || list[1].ID != 2 {
		t.Errorf("got %+v", list)
	}
	if _, ok := v.Incident(1); ok {
		t.Error("incident 1 should be evicted")
	}
}

func TestView_Events_NewestFirstWithinWindow(t *testing.T) {
	v := New(10, 10)
	base := time.Unix(1764600000, 0)
	for i := 0; i < 4; i++ {
		v.AddEvent(model.Event{At: base.Add(time.Duration(i) * time.Minute), Detail: string(rune('a' + i))})
	}
	got := v.Events(base.Add(time.Minute), 2)
	if len(got) != 2 || got[0].Detail != "d" || got[1].Detail != "c" {
		t.Errorf("got %+v", got)
	}
}
