package collect

import (
	"context"
	"log/slog"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func (c *Collector) Run(ctx context.Context, every time.Duration, sink func(model.Snapshot)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		snap, err := c.Collect(time.Now())
		if err != nil {
			slog.Warn("collect failed", "err", err)
		} else {
			sink(snap)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
