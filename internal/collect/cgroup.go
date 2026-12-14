package collect

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

type cgroupStat struct {
	UsageUsec uint64
	Mem       model.MemBreakdown
	PIDCount  int
	OK        bool
}

func (s Source) readCgroup(path string) (cgroupStat, error) {
	dir := filepath.Join(s.cgroupRoot, filepath.Clean("/"+path))
	cpu, err := readFlatKeyed(filepath.Join(dir, "cpu.stat"))
	if isGone(err) {
		return cgroupStat{}, nil
	}
	if err != nil {
		return cgroupStat{}, fmt.Errorf("collect: read cgroup %s: %w", path, err)
	}
	mem, err := readFlatKeyed(filepath.Join(dir, "memory.stat"))
	if err != nil && !isGone(err) {
		return cgroupStat{}, fmt.Errorf("collect: read cgroup %s: %w", path, err)
	}
	return cgroupStat{
		UsageUsec: cpu["usage_usec"],
		Mem:       memBreakdown(mem, readSingle(filepath.Join(dir, "memory.swap.current"))),
		PIDCount:  int(readSingle(filepath.Join(dir, "pids.current"))),
		OK:        true,
	}, nil
}

func memBreakdown(stat map[string]uint64, swapBytes uint64) model.MemBreakdown {
	kernel, ok := stat["kernel"]
	if !ok {
		kernel = stat["slab"] + stat["kernel_stack"] + stat["pagetables"] + stat["sock"] + stat["percpu"]
	}
	return model.MemBreakdown{
		AnonBytes:   stat["anon"],
		FileBytes:   stat["file"],
		ShmemBytes:  stat["shmem"],
		KernelBytes: kernel,
		SwapBytes:   swapBytes,
	}
}

func readFlatKeyed(path string) (map[string]uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]uint64{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		key, val, ok := strings.Cut(sc.Text(), " ")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(val), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse %s %q: %w", filepath.Base(path), key, err)
		}
		out[key] = n
	}
	return out, sc.Err()
}

func readSingle(path string) uint64 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
