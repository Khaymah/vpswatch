package store

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestStore_AppRecords_RoundTripKeepsFirstSeen(t *testing.T) {
	s := openTest(t)
	t0 := time.Unix(1764600000, 0)
	rec := model.AppRecord{ID: "pm2:api", FirstSeen: t0, State: model.AppRunning, StateSince: t0, SinceExact: true, LastActiveAt: t0}
	if err := s.SaveAppRecords(ctx, []model.AppRecord{rec}, t0); err != nil {
		t.Fatal(err)
	}
	rec.FirstSeen, rec.State, rec.StateSince = t0.Add(time.Hour), model.AppStopped, t0.Add(time.Hour)
	if err := s.SaveAppRecords(ctx, []model.AppRecord{rec}, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := s.AppRecords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r := got["pm2:api"]
	if !r.FirstSeen.Equal(t0) || r.State != model.AppStopped || !r.StateSince.Equal(t0.Add(time.Hour)) || !r.SinceExact || !r.LastRequestAt.IsZero() {
		t.Errorf("got %+v", r)
	}
}
