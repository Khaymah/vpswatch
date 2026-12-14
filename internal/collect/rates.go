package collect

import "time"

func sinceSecs(prevAt time.Time, known, fresh bool, t tick) float64 {
	switch {
	case known:
		return t.at.Sub(prevAt).Seconds()
	case fresh:
		return t.interval.Seconds()
	default:
		return 0
	}
}

func cpuPct(prevSec, curSec float64, known bool, secs float64, cpuCount int) float64 {
	if !known {
		prevSec = 0
	}
	return perSec(prevSec, curSec, secs) / float64(cpuCount) * 100
}

func ioRates(prev, cur procIO, known bool, secs float64) (readPerSec, writePerSec float64) {
	if !cur.OK || (known && !prev.OK) {
		return 0, 0
	}
	if !known {
		prev = procIO{}
	}
	return perSec(float64(prev.ReadBytes), float64(cur.ReadBytes), secs),
		perSec(float64(prev.WriteBytes), float64(cur.WriteBytes), secs)
}

func perSec(prev, cur, secs float64) float64 {
	if secs <= 0 {
		return 0
	}
	return delta(prev, cur) / secs
}
