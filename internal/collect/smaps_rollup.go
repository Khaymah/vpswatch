//go:build linux

package collect

import "github.com/prometheus/procfs"

// shortcut: PSS for every proc on each slow tick, limit to top-N by RSS if the VPS budget check fails
func readPSS(p procfs.Proc) uint64 {
	r, err := p.ProcSMapsRollup()
	if err != nil {
		return 0
	}
	return r.Pss
}
