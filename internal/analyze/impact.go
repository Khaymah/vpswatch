package analyze

import (
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const minImpactErrors = 5

var impactKinds = map[string]bool{
	model.EventUnitFailed:    true,
	model.EventAppRestarted:  true,
	model.EventProcessKilled: true,
	model.EventFindingOpened: true,
}

func ImpactEvent(e model.Event) bool { return impactKinds[e.Kind] }

func SiteErrors(start, end time.Time, traffic []model.HourTraffic) (errs, usual int, ok bool) {
	first, last := start.Truncate(time.Hour), end.Truncate(time.Hour)
	found := false
	var others []int
	for _, h := range traffic {
		switch {
		case !h.At.Before(first) && !h.At.After(last):
			errs, found = max(errs, h.Errors5xx), true
		case h.Requests > 0:
			others = append(others, h.Errors5xx)
		}
	}
	if !found || len(others) < 3 {
		return 0, 0, false
	}
	sort.Ints(others)
	usual = others[len(others)/2]
	return errs, usual, errs >= minImpactErrors && errs >= 3*max(usual, 1)
}
