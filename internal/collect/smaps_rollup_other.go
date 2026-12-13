//go:build !linux

package collect

import "github.com/prometheus/procfs"

func readPSS(procfs.Proc) uint64 {
	return 0
}
