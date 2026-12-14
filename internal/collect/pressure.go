package collect

import (
	"fmt"

	"github.com/prometheus/procfs"

	"github.com/Khaymah/vpswatch/internal/model"
)

func (s Source) readPressure() (model.PressureSet, error) {
	var out model.PressureSet
	for _, r := range []struct {
		name string
		dst  *model.Pressure
	}{{"cpu", &out.CPU}, {"memory", &out.Memory}, {"io", &out.IO}} {
		st, err := s.proc.PSIStatsForResource(r.name)
		if isGone(err) {
			continue
		}
		if err != nil {
			return model.PressureSet{}, fmt.Errorf("collect: read pressure %s: %w", r.name, err)
		}
		*r.dst = pressure(st)
	}
	return out, nil
}

func pressure(st procfs.PSIStats) model.Pressure {
	var p model.Pressure
	if st.Some != nil {
		p.SomeAvg10Pct, p.SomeAvg60Pct, p.SomeAvg300Pct = st.Some.Avg10, st.Some.Avg60, st.Some.Avg300
		p.SomeTotalUsec = st.Some.Total
	}
	if st.Full != nil {
		p.FullAvg10Pct, p.FullAvg60Pct, p.FullAvg300Pct = st.Full.Avg10, st.Full.Avg60, st.Full.Avg300
		p.FullTotalUsec = st.Full.Total
	}
	return p
}
