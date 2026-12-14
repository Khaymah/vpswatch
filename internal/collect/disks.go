package collect

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

type FSStats struct {
	BlockSize   uint64
	Blocks      uint64
	BlocksFree  uint64
	BlocksAvail uint64
	Files       uint64
	FilesFree   uint64
}

type StatFS func(path string) (FSStats, error)

var pseudoFS = map[string]bool{
	"proc": true, "sysfs": true, "tmpfs": true, "devtmpfs": true, "devpts": true, "cgroup": true, "cgroup2": true,
	"securityfs": true, "debugfs": true, "tracefs": true, "pstore": true, "bpf": true, "mqueue": true, "hugetlbfs": true,
	"configfs": true, "fusectl": true, "autofs": true, "binfmt_misc": true, "rpc_pipefs": true, "nsfs": true,
	"squashfs": true, "efivarfs": true, "ramfs": true, "overlay": true, "fuse.lxcfs": true, "nfs": true, "nfs4": true,
	"cifs": true, "smb3": true, "fuse.sshfs": true,
}

var skippedMountRoots = []string{"/proc", "/sys", "/dev", "/run", "/snap", "/var/lib/docker", "/var/lib/containers"}

type mountEntry struct {
	device, point, fsType string
}

func readMountTable(src Source) ([]mountEntry, error) {
	b, err := src.ReadFile("proc/mounts")
	if err != nil {
		return nil, fmt.Errorf("collect: read proc/mounts: %w", err)
	}
	var out []mountEntry
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		out = append(out, mountEntry{device: f[0], point: unescapeMount(f[1]), fsType: f[2]})
	}
	return out, nil
}

func unescapeMount(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}

func realMount(m mountEntry) bool {
	if pseudoFS[m.fsType] || !strings.HasPrefix(m.point, "/") {
		return false
	}
	for _, r := range skippedMountRoots {
		if m.point == r || strings.HasPrefix(m.point, r+"/") {
			return false
		}
	}
	return true
}

func ReadDisks(src Source, statfs StatFS) ([]model.DiskUsage, error) {
	mounts, err := readMountTable(src)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(mounts, func(i, j int) bool { return len(mounts[i].point) < len(mounts[j].point) })
	seen := map[string]bool{}
	var out []model.DiskUsage
	for _, m := range mounts {
		if !realMount(m) || seen[m.device] {
			continue
		}
		st, err := statfs(m.point)
		if err != nil || st.Blocks == 0 {
			continue
		}
		seen[m.device] = true
		total := st.Blocks * st.BlockSize
		free := st.BlocksFree * st.BlockSize
		d := model.DiskUsage{
			Mount: m.point, Device: m.device, FSType: m.fsType,
			TotalBytes: total, UsedBytes: total - min(free, total), AvailBytes: st.BlocksAvail * st.BlockSize,
			InodesTotal: st.Files,
		}
		if st.Files >= st.FilesFree {
			d.InodesUsed = st.Files - st.FilesFree
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mount < out[j].Mount })
	return out, nil
}
