package alert

import (
	"testing"
	"time"
)

func TestLimiter_CooldownAndHourlyCap(t *testing.T) {
	l := &Limiter{Cooldown: 10 * time.Minute, MaxPerHour: 2}
	now := time.Unix(1764600000, 0)
	if !l.Allow("a", now, false) || l.Allow("a", now.Add(time.Minute), false) {
		t.Fatal("cooldown not applied")
	}
	if !l.Allow("b", now, false) || l.Allow("c", now, false) {
		t.Fatal("hourly cap not applied")
	}
	if !l.Allow("crit", now, true) {
		t.Fatal("urgent alert blocked by hourly cap")
	}
	if !l.Allow("c", now.Add(61*time.Minute), false) {
		t.Fatal("cap did not reset after an hour")
	}
}

func TestLimiter_PrunesExpiredKeys(t *testing.T) {
	l := &Limiter{Cooldown: time.Minute}
	now := time.Unix(1764600000, 0)
	for i := 0; i < 1000; i++ {
		l.Allow(string(rune(i+1000)), now.Add(time.Duration(i)*time.Minute), false)
	}
	if len(l.last) > pruneAbove+1 {
		t.Errorf("limiter kept %d keys", len(l.last))
	}
}
