package accesslog

import (
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	hours        = 48
	maxPaths     = 300
	clockSkew    = 5 * time.Minute
	slowPaths    = 5
	minTimedHits = 5
)

type bucket struct {
	hour     int64
	requests int
	bots     int
	err5xx   int
}

var timeBounds = [...]int{5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000, 10000, 30000}

type timeHist [len(timeBounds) + 1]uint32

func (h *timeHist) add(ms int) {
	for i, b := range timeBounds {
		if ms <= b {
			h[i]++
			return
		}
	}
	h[len(timeBounds)]++
}

func (h *timeHist) quantile(q float64, total, maxMs int) int {
	if total == 0 {
		return 0
	}
	need := uint32(float64(total)*q + 0.999999)
	var seen uint32
	for i, n := range h {
		seen += n
		if seen >= need {
			if i < len(timeBounds) && timeBounds[i] < maxMs {
				return timeBounds[i]
			}
			return maxMs
		}
	}
	return maxMs
}

type pathCount struct {
	requests, err5xx int
	timed, maxMs     int
	totalMs          int64
	hist             timeHist
}

type Stats struct {
	LastRequestAt time.Time
	LastHumanAt   time.Time
	buckets       [hours]bucket
	paths         map[string]*pathCount
	pathsDay      int64
	timed, maxMs  int
	hist          timeHist
}

func newStats() *Stats { return &Stats{paths: map[string]*pathCount{}} }

func (s *Stats) add(h Hit, now time.Time) {
	if h.At.After(now.Add(clockSkew)) {
		return
	}
	if h.At.After(s.LastRequestAt) {
		s.LastRequestAt = h.At
	}
	if !h.Bot && h.At.After(s.LastHumanAt) {
		s.LastHumanAt = h.At
	}
	hour := h.At.Unix() / 3600
	if hour <= now.Unix()/3600-hours || hour < 0 {
		return
	}
	b := &s.buckets[hour%hours]
	if b.hour != hour {
		*b = bucket{hour: hour}
	}
	b.requests++
	if h.Bot {
		b.bots++
	}
	if h.Status >= 500 {
		b.err5xx++
	}
	day := h.At.Unix() / 86400
	if day != s.pathsDay {
		if day < s.pathsDay {
			return
		}
		s.paths, s.pathsDay = map[string]*pathCount{}, day
		s.timed, s.maxMs, s.hist = 0, 0, timeHist{}
	}
	if h.Bot {
		return
	}
	pc, ok := s.paths[h.Path]
	if !ok {
		if len(s.paths) >= maxPaths && !s.dropRarePaths() {
			return
		}
		pc = &pathCount{}
		s.paths[h.Path] = pc
	}
	pc.requests++
	if h.Status >= 500 {
		pc.err5xx++
	}
	if h.Timed {
		pc.timed++
		pc.totalMs += int64(h.Millis)
		pc.maxMs = max(pc.maxMs, h.Millis)
		pc.hist.add(h.Millis)
		s.timed++
		s.maxMs = max(s.maxMs, h.Millis)
		s.hist.add(h.Millis)
	}
}

func (s *Stats) dropRarePaths() bool {
	dropped := false
	for p, c := range s.paths {
		if c.requests <= 1 {
			delete(s.paths, p)
			dropped = true
		}
	}
	return dropped
}

type Summary = model.Traffic

func (s *Stats) Summary(now time.Time, top int) Summary {
	out := Summary{LastRequestAt: s.LastRequestAt, LastHumanAt: s.LastHumanAt}
	if s.timed >= minTimedHits {
		out.TimedRequests = s.timed
		out.P50Millis, out.P95Millis = s.hist.quantile(0.5, s.timed, s.maxMs), s.hist.quantile(0.95, s.timed, s.maxMs)
	}
	cur := now.Unix() / 3600
	for _, b := range s.buckets {
		if b.hour > cur-24 && b.hour <= cur {
			out.Requests24h += b.requests
			out.BotRequests24h += b.bots
			out.Errors5xx24h += b.err5xx
		}
	}
	for p, c := range s.paths {
		hit := model.PathHit{Path: p, Requests: c.requests, Errors5xx: c.err5xx}
		if c.timed > 0 {
			hit.Timed, hit.AvgMillis, hit.MaxMillis = c.timed, int(c.totalMs/int64(c.timed)), c.maxMs
			hit.P95Millis = c.hist.quantile(0.95, c.timed, c.maxMs)
		}
		out.TopPaths = append(out.TopPaths, hit)
		if c.timed >= minTimedHits {
			out.SlowPaths = append(out.SlowPaths, hit)
		}
	}
	sort.Slice(out.SlowPaths, func(i, j int) bool {
		if out.SlowPaths[i].AvgMillis != out.SlowPaths[j].AvgMillis {
			return out.SlowPaths[i].AvgMillis > out.SlowPaths[j].AvgMillis
		}
		return out.SlowPaths[i].Path < out.SlowPaths[j].Path
	})
	if len(out.SlowPaths) > slowPaths {
		out.SlowPaths = out.SlowPaths[:slowPaths]
	}
	sort.Slice(out.TopPaths, func(i, j int) bool {
		if out.TopPaths[i].Requests != out.TopPaths[j].Requests {
			return out.TopPaths[i].Requests > out.TopPaths[j].Requests
		}
		return out.TopPaths[i].Path < out.TopPaths[j].Path
	})
	if len(out.TopPaths) > top {
		out.TopPaths = out.TopPaths[:top]
	}
	return out
}

func (s *Stats) Hourly(now time.Time) []model.HourTraffic {
	cur := now.Unix() / 3600
	out := []model.HourTraffic{}
	for _, b := range s.buckets {
		if b.requests > 0 && b.hour > cur-hours && b.hour <= cur {
			out = append(out, model.HourTraffic{At: time.Unix(b.hour*3600, 0), Requests: b.requests, Bots: b.bots, Errors5xx: b.err5xx})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}
