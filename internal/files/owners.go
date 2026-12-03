package files

import (
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

var CommonRoots = []string{"/var/log", "/var/backups", "/var/www", "/srv", "/opt", "/home", "/root", "/tmp", "/var/lib"}

func Owners(fsys FS, groups []model.Group, units []model.Unit, vhosts []model.Vhost, extraRoots []string) []model.PathOwner {
	seen := map[string]bool{}
	var out []model.PathOwner
	add := func(p, group, source string) {
		p = path.Clean(p)
		if !usable(p) {
			return
		}
		real, err := fsys.RealPath(strings.TrimPrefix(p, "/"))
		if err != nil {
			return
		}
		p = path.Clean(real)
		if !usable(p) || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, model.PathOwner{Path: p, GroupKey: group, Source: source})
	}
	for _, u := range units {
		if u.WorkingDir != "" && !strings.HasPrefix(u.WorkingDir, "!") {
			add(strings.TrimPrefix(u.WorkingDir, "-"), u.Name, "working_dir")
		}
	}
	for _, g := range groups {
		if g.Kind == model.KindKernel || g.Kind == model.KindUserSession {
			continue
		}
		for _, k := range g.Procs {
			cwd, err := fsys.Readlink("proc/" + strconv.Itoa(int(k.PID)) + "/cwd")
			if err == nil {
				add(cwd, g.Key, "cwd")
			}
		}
	}
	for _, v := range vhosts {
		if v.Root != "" {
			name := v.File
			if len(v.ServerNames) > 0 {
				name = v.ServerNames[0]
			}
			add(v.Root, "vhost:"+name, "nginx_root")
		}
	}
	for _, r := range CommonRoots {
		add(r, "", "common")
	}
	for _, r := range extraRoots {
		add(r, "", "configured")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func usable(p string) bool {
	if p == "/" || p == "." || !strings.HasPrefix(p, "/") {
		return false
	}
	for _, skip := range []string{"/proc", "/sys", "/dev", "/run", "/boot", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc"} {
		if p == skip || strings.HasPrefix(p, skip+"/") {
			return false
		}
	}
	return true
}
