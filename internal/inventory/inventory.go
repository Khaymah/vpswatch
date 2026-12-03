package inventory

import (
	"context"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type Collector struct {
	FS            FS
	Runner        Runner
	Redact        func(string) string
	NginxConfDirs []string
}

func (c Collector) Collect(ctx context.Context, now time.Time) model.Inventory {
	inv := model.Inventory{At: now}
	var err error
	if inv.Units, err = Units(ctx, c.Runner); err != nil {
		inv.Errors = append(inv.Errors, err.Error())
	}
	if inv.Timers, err = Timers(ctx, c.Runner); err != nil {
		inv.Errors = append(inv.Errors, err.Error())
	}
	inv.Cron = Cron(c.FS, c.Redact)
	inv.PM2 = PM2(c.FS)
	inv.Vhosts = Vhosts(c.FS, c.NginxConfDirs)
	return inv
}
