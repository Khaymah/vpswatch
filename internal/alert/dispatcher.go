package alert

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	goneAfter  = 2
	queueSize  = 128
	sendWithin = 15 * time.Second
	maxOpen    = 512
)

type Target struct {
	Channel config.Channel
	Sender  Sender
}

type Options struct {
	Host        string
	Language    string
	MinSeverity string
	Cooldown    time.Duration
	MaxPerHour  int
	Targets     []Target
}

type openInsight struct {
	Insight model.Insight   `json:"insight"`
	Items   int             `json:"items"`
	Missing int             `json:"missing"`
	Sent    map[string]bool `json:"sent"`
}

type state struct {
	Seeded     bool                   `json:"seeded"`
	Open       map[string]openInsight `json:"open"`
	LastDigest time.Time              `json:"last_digest"`
}

type job struct {
	target Target
	msg    Message
	lang   string
}

type Dispatcher struct {
	mu      sync.Mutex
	opts    Options
	limiter *Limiter
	st      state
	file    string
	status  map[string]model.ChannelStatus
	queue   chan job
}

func NewDispatcher(stateFile string, o Options) *Dispatcher {
	d := &Dispatcher{file: stateFile, status: map[string]model.ChannelStatus{}, queue: make(chan job, queueSize), st: state{Open: map[string]openInsight{}}}
	if b, err := os.ReadFile(stateFile); err == nil {
		var st state
		if json.Unmarshal(b, &st) == nil && st.Open != nil {
			d.st = st
		}
	}
	d.Configure(o)
	return d
}

func (d *Dispatcher) Configure(o Options) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.opts = o
	d.limiter = &Limiter{Cooldown: o.Cooldown, MaxPerHour: o.MaxPerHour}
	keep := map[string]model.ChannelStatus{}
	for _, t := range o.Targets {
		st := d.status[t.Channel.ID]
		st.ID, st.Name, st.Type = t.Channel.ID, t.Channel.Name, t.Channel.Type
		keep[t.Channel.ID] = st
	}
	d.status = keep
}

func (d *Dispatcher) Status() []model.ChannelStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]model.ChannelStatus, 0, len(d.status))
	for _, s := range d.status {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func minutes(clock string) int {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		return 0
	}
	return t.Hour()*60 + t.Minute()
}

func quiet(ch config.Channel, now time.Time) bool {
	if ch.QuietFrom == "" || ch.QuietTo == "" {
		return false
	}
	from, to, cur := minutes(ch.QuietFrom), minutes(ch.QuietTo), now.Hour()*60+now.Minute()
	if from <= to {
		return cur >= from && cur < to
	}
	return cur >= from || cur < to
}

func (d *Dispatcher) wants(t Target, kind, severity string, now time.Time) bool {
	ch := t.Channel
	floor := ch.MinSeverity
	if floor == "" {
		floor = d.opts.MinSeverity
	}
	switch {
	case !ch.Enabled || t.Sender == nil:
		return false
	case model.SeverityRank(severity) < model.SeverityRank(floor):
		return false
	case len(ch.Kinds) > 0 && !slices.Contains(ch.Kinds, kind):
		return false
	case severity != model.SeverityCritical && quiet(ch, now):
		return false
	}
	return true
}

func (d *Dispatcher) lang(t Target) string {
	if t.Channel.Language != "" {
		return t.Channel.Language
	}
	return d.opts.Language
}

func (d *Dispatcher) enqueue(t Target, m Message) bool {
	select {
	case d.queue <- job{target: t, msg: m, lang: d.lang(t)}:
		return true
	default:
		slog.Warn("notification queue full, will retry", "channel", t.Channel.ID)
		return false
	}
}

func (d *Dispatcher) Insights(now time.Time, list []model.Insight) {
	d.mu.Lock()
	defer d.mu.Unlock()
	seen := map[string]bool{}
	for _, i := range list {
		if i.ID == "" {
			continue
		}
		seen[i.ID] = true
		o, known := d.st.Open[i.ID]
		if !known && len(d.st.Open) >= maxOpen {
			continue
		}
		if !known || len(i.Items) > o.Items || model.SeverityRank(i.Severity) > model.SeverityRank(o.Insight.Severity) {
			o.Sent = map[string]bool{}
		}
		o.Insight, o.Items, o.Missing = i, len(i.Items), 0
		for _, t := range d.opts.Targets {
			if o.Sent[t.Channel.ID] || !d.wants(t, i.Kind, i.Severity, now) {
				continue
			}
			if !d.limiter.Allow(i.ID+"|"+t.Channel.ID, now, i.Severity == model.SeverityCritical) {
				continue
			}
			if d.enqueue(t, FromInsight(i, d.opts.Host, now)) {
				o.Sent[t.Channel.ID] = true
			}
		}
		d.st.Open[i.ID] = o
	}
	for id, o := range d.st.Open {
		if seen[id] {
			continue
		}
		o.Missing++
		if o.Missing < goneAfter {
			d.st.Open[id] = o
			continue
		}
		for _, t := range d.opts.Targets {
			if o.Sent[t.Channel.ID] && t.Channel.Enabled && t.Sender != nil {
				m := FromInsight(o.Insight, d.opts.Host, now)
				m.Recovered = true
				d.enqueue(t, m)
			}
		}
		delete(d.st.Open, id)
	}
	d.st.Seeded = true
	d.save()
}

func (d *Dispatcher) Event(e model.Event) {
	d.mu.Lock()
	defer d.mu.Unlock()
	title := e.Text
	if title.AR == "" && title.EN == "" {
		title = model.Text{AR: e.Detail, EN: e.Detail}
	}
	m := Message{ID: e.Kind, Host: d.opts.Host, Kind: e.Kind, Severity: e.Severity, Title: title, At: e.At}
	for _, t := range d.opts.Targets {
		if d.wants(t, e.Kind, e.Severity, e.At) && d.limiter.Allow(e.Kind+"|"+e.GroupKey+"|"+t.Channel.ID, e.At, e.Severity == model.SeverityCritical) {
			d.enqueue(t, m)
		}
	}
}

func (d *Dispatcher) Announce(e model.Event) {
	d.mu.Lock()
	defer d.mu.Unlock()
	title := e.Text
	if title.AR == "" && title.EN == "" {
		title = model.Text{AR: e.Detail, EN: e.Detail}
	}
	m := Message{ID: e.Kind, Host: d.opts.Host, Kind: e.Kind, Severity: e.Severity, Title: title, At: e.At}
	for _, t := range d.opts.Targets {
		if t.Channel.Enabled && t.Sender != nil {
			d.enqueue(t, m)
		}
	}
}

func (d *Dispatcher) DigestDue(now time.Time, weekday, hour int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return int(now.Weekday()) == weekday && now.Hour() == hour && now.Sub(d.st.LastDigest) > 24*time.Hour
}

func (d *Dispatcher) Digest(now time.Time, m Message) {
	d.mu.Lock()
	defer d.mu.Unlock()
	m.Digest, m.Host, m.At = true, d.opts.Host, now
	for _, t := range d.opts.Targets {
		if t.Channel.Enabled && t.Sender != nil {
			d.enqueue(t, m)
		}
	}
	d.st.LastDigest = now
	d.save()
}

func (d *Dispatcher) Test(ctx context.Context, channelID string) error {
	d.mu.Lock()
	var target *Target
	for n := range d.opts.Targets {
		if d.opts.Targets[n].Channel.ID == channelID {
			target = &d.opts.Targets[n]
		}
	}
	host := d.opts.Host
	d.mu.Unlock()
	if target == nil {
		return errors.New("alert: no such channel")
	}
	if target.Sender == nil {
		return errors.New("alert: the channel has no address or credential yet")
	}
	m := Message{ID: "test", Host: host, Kind: "test", Severity: model.SeverityInfo, Test: true, At: time.Now(),
		Title: model.Text{AR: "رسالة تجريبية من vpswatch. الإشعارات تعمل على هذه القناة.", EN: "A test message from vpswatch. Notifications work on this channel."}}
	sctx, cancel := context.WithTimeout(ctx, sendWithin)
	defer cancel()
	err := target.Sender.Send(sctx, m, d.lang(*target))
	d.record(channelID, err)
	return err
}

func (d *Dispatcher) record(id string, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	st, ok := d.status[id]
	if !ok {
		return
	}
	if err != nil {
		st.LastErrorAt, st.LastError = time.Now(), strings.TrimPrefix(err.Error(), "alert: ")
	} else {
		st.LastOKAt, st.LastError = time.Now(), ""
	}
	d.status[id] = st
}

func (d *Dispatcher) save() {
	if d.file == "" {
		return
	}
	b, err := json.Marshal(d.st)
	if err != nil {
		return
	}
	if err := config.WriteAtomic(d.file, b); err != nil {
		slog.Warn("notification state not saved", "err", err)
	}
}

func (d *Dispatcher) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-d.queue:
			sctx, cancel := context.WithTimeout(ctx, sendWithin)
			err := j.target.Sender.Send(sctx, j.msg, j.lang)
			cancel()
			d.record(j.target.Channel.ID, err)
			if err != nil {
				slog.Warn("notification not delivered", "channel", j.target.Channel.ID, "kind", j.msg.Kind, "err", err)
			}
		}
	}
}
