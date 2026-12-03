package alert

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type Sender interface {
	Send(ctx context.Context, text string) error
}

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

type Notifier struct {
	sender      Sender
	limiter     *Limiter
	minSeverity int
	host        string
	queue       chan model.Event
}

func NewNotifier(s Sender, l *Limiter, minSeverity, host string) *Notifier {
	return &Notifier{sender: s, limiter: l, minSeverity: model.SeverityRank(minSeverity), host: host, queue: make(chan model.Event, 64)}
}

func (n *Notifier) Notify(e model.Event) {
	if model.SeverityRank(e.Severity) < n.minSeverity {
		return
	}
	if len(n.queue) == cap(n.queue) {
		slog.Warn("alert queue full, dropping alert", "kind", e.Kind)
		return
	}
	if !n.limiter.Allow(e.Kind+"|"+e.GroupKey+"|"+e.Path, e.At, e.Severity == model.SeverityCritical) {
		slog.Debug("alert suppressed by rate limit", "kind", e.Kind, "group_key", e.GroupKey)
		return
	}
	select {
	case n.queue <- e:
	default:
		slog.Warn("alert queue full, dropping alert", "kind", e.Kind)
	}
}

func (n *Notifier) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-n.queue:
			sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			if err := n.sender.Send(sctx, Format(e, n.host)); err != nil {
				slog.Warn("alert not delivered", "kind", e.Kind, "err", err)
			}
			cancel()
		}
	}
}

func Format(e model.Event, host string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] %s %s\n", strings.ToUpper(e.Severity), host, strings.ReplaceAll(e.Kind, "_", " "))
	if e.GroupKey != "" {
		fmt.Fprintf(&b, "group: %s\n", e.GroupKey)
	}
	if e.Path != "" {
		fmt.Fprintf(&b, "path: %s\n", e.Path)
	}
	b.WriteString(e.Detail)
	fmt.Fprintf(&b, "\n%s", e.At.UTC().Format(time.RFC3339))
	return b.String()
}
