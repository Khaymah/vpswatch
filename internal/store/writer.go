package store

import (
	"context"
	"log/slog"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type WriterOptions struct {
	FlushEvery  time.Duration
	GroupEvery  time.Duration
	RollupEvery time.Duration
	PruneEvery  time.Duration
	Retention   Retention
}

func DefaultWriterOptions() WriterOptions {
	return WriterOptions{FlushEvery: 10 * time.Second, GroupEvery: 10 * time.Second, RollupEvery: time.Minute, PruneEvery: time.Hour, Retention: DefaultRetention()}
}

type Writer struct {
	s         *Store
	opts      WriterOptions
	in        chan model.Snapshot
	lastGroup time.Time
	pending   Batch
}

func NewWriter(s *Store, opts WriterOptions) *Writer {
	return &Writer{s: s, opts: opts, in: make(chan model.Snapshot, 64)}
}

func (w *Writer) Add(snap model.Snapshot) {
	select {
	case w.in <- snap:
	default:
		slog.Warn("store writer queue full, dropping sample")
	}
}

func GroupRows(at time.Time, groups []model.Group) []GroupRow {
	out := make([]GroupRow, 0, len(groups))
	for _, g := range groups {
		out = append(out, GroupRow{Key: g.Key, Point: model.GroupPoint{
			At:               at,
			CPUPct:           g.CPUPct,
			Mem:              g.Mem,
			ReadBytesPerSec:  g.ReadBytesPerSec,
			WriteBytesPerSec: g.WriteBytesPerSec,
			FDCount:          g.FDCount,
			ThreadCount:      g.ThreadCount,
			ProcCount:        len(g.Procs),
		}})
	}
	return out
}

func (w *Writer) accept(snap model.Snapshot) {
	if snap.Interval == 0 {
		return
	}
	p := model.PointOf(snap.Host)
	p.At = snap.At
	w.pending.Hosts = append(w.pending.Hosts, p)
	if snap.At.Sub(w.lastGroup) >= w.opts.GroupEvery {
		w.pending.Groups = append(w.pending.Groups, GroupRows(snap.At, snap.Groups)...)
		w.lastGroup = snap.At
	}
}

func (w *Writer) flush(ctx context.Context) {
	if w.pending.Empty() {
		return
	}
	if err := w.s.WriteBatch(ctx, w.pending); err != nil {
		slog.Error("store write failed", "err", err, "host_rows", len(w.pending.Hosts), "group_rows", len(w.pending.Groups))
	}
	w.pending = Batch{}
}

func (w *Writer) Run(ctx context.Context) {
	flush := time.NewTicker(w.opts.FlushEvery)
	rollup := time.NewTicker(w.opts.RollupEvery)
	prune := time.NewTicker(w.opts.PruneEvery)
	defer flush.Stop()
	defer rollup.Stop()
	defer prune.Stop()
	for {
		select {
		case <-ctx.Done():
			w.drain()
			w.flush(context.Background())
			return
		case snap := <-w.in:
			w.accept(snap)
		case <-flush.C:
			w.flush(ctx)
		case now := <-rollup.C:
			if err := w.s.Rollup(ctx, now); err != nil {
				slog.Error("store rollup failed", "err", err)
			}
		case now := <-prune.C:
			if err := w.s.Prune(ctx, now, w.opts.Retention); err != nil {
				slog.Error("store prune failed", "err", err)
			}
		}
	}
}

func (w *Writer) drain() {
	for {
		select {
		case snap := <-w.in:
			w.accept(snap)
		default:
			return
		}
	}
}
