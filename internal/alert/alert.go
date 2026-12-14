package alert

import (
	"sync"
	"time"
)

type Limiter struct {
	Cooldown   time.Duration
	MaxPerHour int

	mu   sync.Mutex
	last map[string]time.Time
	sent []time.Time
}

const pruneAbove = 256

func (l *Limiter) Allow(key string, now time.Time, urgent bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[string]time.Time{}
	}
	if len(l.last) > pruneAbove {
		for k, t := range l.last {
			if now.Sub(t) >= l.Cooldown {
				delete(l.last, k)
			}
		}
	}
	if t, ok := l.last[key]; ok && now.Sub(t) < l.Cooldown {
		return false
	}
	cut := 0
	for cut < len(l.sent) && now.Sub(l.sent[cut]) >= time.Hour {
		cut++
	}
	l.sent = l.sent[cut:]
	if !urgent && l.MaxPerHour > 0 && len(l.sent) >= l.MaxPerHour {
		return false
	}
	l.last[key] = now
	l.sent = append(l.sent, now)
	return true
}
