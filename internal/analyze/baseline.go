package analyze

import (
	"math"
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type GroupStats struct {
	Samples        int
	Span           time.Duration
	AvgCPUPct      float64
	P95CPUPct      float64
	MaxCPUPct      float64
	EWMACPUPct     float64
	AnonStartBytes uint64
	AnonEndBytes   uint64
	MaxAnonBytes   uint64
	AnonSlope      Trend
	FDSlope        Trend
	AvgIOBytesSec  float64
	AvgSwapBytes   float64
}

type Trend struct {
	PerHour float64
	R2      float64
}

func EWMA(values []float64, alpha float64) float64 {
	if len(values) == 0 {
		return 0
	}
	e := values[0]
	for _, v := range values[1:] {
		e += alpha * (v - e)
	}
	return e
}

func Percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	idx := int(math.Ceil(p/100*float64(len(s)))) - 1
	if idx < 0 {
		idx = 0
	}
	return s[idx]
}

func Slope(at []time.Time, values []float64) Trend {
	n := float64(len(values))
	if len(values) < 3 || len(at) != len(values) {
		return Trend{}
	}
	t0 := at[0]
	var sx, sy, sxx, sxy, syy float64
	for i, v := range values {
		x := at[i].Sub(t0).Hours()
		sx += x
		sy += v
		sxx += x * x
		sxy += x * v
		syy += v * v
	}
	den := n*sxx - sx*sx
	if den == 0 {
		return Trend{}
	}
	slope := (n*sxy - sx*sy) / den
	vy := n*syy - sy*sy
	r2 := 1.0
	if vy > 0 {
		r := (n*sxy - sx*sy) / math.Sqrt(den*vy)
		r2 = r * r
	}
	return Trend{PerHour: slope, R2: r2}
}

func Stats(points []model.GroupPoint) GroupStats {
	var st GroupStats
	st.Samples = len(points)
	if len(points) == 0 {
		return st
	}
	st.Span = points[len(points)-1].At.Sub(points[0].At)
	cpu := make([]float64, len(points))
	anon := make([]float64, len(points))
	fds := make([]float64, len(points))
	at := make([]time.Time, len(points))
	var io, swap float64
	for i, p := range points {
		cpu[i], anon[i], fds[i], at[i] = p.CPUPct, float64(p.Mem.AnonBytes), float64(p.FDCount), p.At
		st.AvgCPUPct += p.CPUPct
		st.MaxCPUPct = math.Max(st.MaxCPUPct, p.CPUPct)
		st.MaxAnonBytes = max(st.MaxAnonBytes, p.Mem.AnonBytes)
		io += p.ReadBytesPerSec + p.WriteBytesPerSec
		swap += float64(p.Mem.SwapBytes)
	}
	n := float64(len(points))
	st.AvgCPUPct /= n
	st.AvgIOBytesSec = io / n
	st.AvgSwapBytes = swap / n
	st.P95CPUPct = Percentile(cpu, 95)
	st.EWMACPUPct = EWMA(cpu, 0.1)
	st.AnonStartBytes, st.AnonEndBytes = points[0].Mem.AnonBytes, points[len(points)-1].Mem.AnonBytes
	st.AnonSlope = Slope(at, anon)
	st.FDSlope = Slope(at, fds)
	return st
}
