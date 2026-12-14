package files

import (
	"strings"
)

type mount struct {
	point   string
	options []string
}

func readMounts(fsys FS) []mount {
	b, err := fsys.ReadFile("proc/mounts")
	if err != nil {
		return nil
	}
	var out []mount
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 4 {
			out = append(out, mount{point: strings.ReplaceAll(f[1], `\040`, " "), options: strings.Split(f[3], ",")})
		}
	}
	return out
}

func AtimeMode(mounts []mount, p string) string {
	best := -1
	for i, m := range mounts {
		if (p == m.point || strings.HasPrefix(p, strings.TrimSuffix(m.point, "/")+"/")) && (best < 0 || len(m.point) > len(mounts[best].point)) {
			best = i
		}
	}
	if best < 0 {
		return "unknown"
	}
	mode := "relatime"
	for _, o := range mounts[best].options {
		switch o {
		case "noatime", "strictatime", "relatime":
			mode = o
		}
	}
	return mode
}
