package collect

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/Khaymah/vpswatch/internal/model"
)

var ErrNoCgroupV2 = errors.New("collect: cgroup v2 not mounted")

type CgroupStat struct {
	UsageUsec uint64
	Mem       model.MemBreakdown
}

func HasCgroupV2(src Source) bool {
	_, err := src.ReadFile("sys/fs/cgroup/cgroup.controllers")
	return err == nil
}

func ReadCgroup(src Source, cgPath string) (CgroupStat, error) {
	dir := path.Join("sys/fs/cgroup", cgPath)
	b, err := src.ReadFile(dir + "/cpu.stat")
	if err != nil {
		return CgroupStat{}, fmt.Errorf("collect: read %s/cpu.stat: %w", dir, err)
	}
	st := CgroupStat{UsageUsec: parseUint(keyValues(b, " ")["usage_usec"])}
	mb, err := src.ReadFile(dir + "/memory.stat")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return CgroupStat{}, fmt.Errorf("collect: read %s/memory.stat: %w", dir, err)
	}
	if err == nil {
		st.Mem = parseMemoryStat(keyValues(mb, " "))
	}
	if sb, err := src.ReadFile(dir + "/memory.swap.current"); err == nil {
		st.Mem.SwapBytes = parseUint(string(sb))
	}
	return st, nil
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
