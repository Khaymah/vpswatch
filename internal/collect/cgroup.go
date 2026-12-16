package collect

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/Khaymah/vpswatch/internal/model"
)

var ErrNoCgroupV2 = errors.New("collect: cgroup v2 not mounted")

func HasCgroupV2(src Source) bool {
	_, err := src.ReadFile("sys/fs/cgroup/cgroup.controllers")
	return err == nil
}

func cgroupDir(cgPath string) string { return path.Join("sys/fs/cgroup", cgPath) }

func ReadCgroupCPU(src Source, cgPath string) (uint64, error) {
	dir := cgroupDir(cgPath)
	b, err := src.ReadFile(dir + "/cpu.stat")
	if err != nil {
		return 0, fmt.Errorf("collect: read %s/cpu.stat: %w", dir, err)
	}
	return parseCgroupCPU(b), nil
}

func parseCgroupCPU(b []byte) uint64 { return parseUint(keyValues(b, " ")["usage_usec"]) }

func ReadCgroupMem(src Source, cgPath string) (model.MemBreakdown, error) {
	dir := cgroupDir(cgPath)
	var mem model.MemBreakdown
	mb, err := src.ReadFile(dir + "/memory.stat")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return mem, fmt.Errorf("collect: read %s/memory.stat: %w", dir, err)
	}
	if err == nil {
		mem = parseMemoryStat(keyValues(mb, " "))
	}
	if sb, err := src.ReadFile(dir + "/memory.swap.current"); err == nil {
		mem.SwapBytes = parseUint(string(sb))
	}
	return mem, nil
}

func parseMemoryStat(kv map[string]string) model.MemBreakdown {
	kernel := parseUint(kv["kernel"])
	if kernel == 0 {
		for _, k := range []string{"kernel_stack", "pagetables", "sec_pagetables", "percpu", "sock", "vmalloc", "slab"} {
			kernel += parseUint(kv[k])
		}
	}
	shmem := parseUint(kv["shmem"])
	file := parseUint(kv["file"])
	return model.MemBreakdown{
		AnonBytes:   parseUint(kv["anon"]),
		FileBytes:   sub(file, shmem),
		ShmemBytes:  shmem,
		KernelBytes: kernel,
	}
}
