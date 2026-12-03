package collect

import (
	"fmt"
	"strconv"
	"strings"
)

const sectorBytes = 512

type DiskCounters struct {
	ReadBytes  uint64
	WriteBytes uint64
}

var stackedDiskPrefixes = []string{"loop", "ram", "zram", "dm-", "md", "sr", "fd", "nbd"}

func ReadDiskStats(src Source) (DiskCounters, error) {
	b, err := src.ReadFile("proc/diskstats")
	if err != nil {
		return DiskCounters{}, fmt.Errorf("collect: read proc/diskstats: %w", err)
	}
	whole := wholeDisks(src)
	var c DiskCounters
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		name := f[2]
		if !whole[name] || stackedDisk(name) {
			continue
		}
		rd, err1 := strconv.ParseUint(f[5], 10, 64)
		wr, err2 := strconv.ParseUint(f[9], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		c.ReadBytes += rd * sectorBytes
		c.WriteBytes += wr * sectorBytes
	}
	return c, nil
}

func wholeDisks(src Source) map[string]bool {
	out := map[string]bool{}
	ents, err := src.ReadDir("sys/block")
	if err != nil {
		return out
	}
	for _, e := range ents {
		out[e.Name()] = true
	}
	return out
}

func stackedDisk(name string) bool {
	for _, p := range stackedDiskPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}
