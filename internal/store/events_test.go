package store

import (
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
