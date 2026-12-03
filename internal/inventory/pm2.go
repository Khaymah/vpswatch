package inventory

import (
	"encoding/json"
	"path"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

type pm2Dump struct {
	Name      string `json:"name"`
	Script    string `json:"pm_exec_path"`
	Cwd       string `json:"pm_cwd"`
	Instances any    `json:"instances"`
}

type pm2Home struct{ owner, dir string }

func pm2Homes(fsys FS) []pm2Home {
	homes := []pm2Home{{"root", "root/.pm2"}, {"system", "etc/.pm2"}}
	if entries, err := fsys.ReadDir("home"); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				homes = append(homes, pm2Home{e.Name(), path.Join("home", e.Name(), ".pm2")})
			}
		}
	}
	return homes
}

func readPID(fsys FS, name string) (int32, bool) {
	b, err := fsys.ReadFile(name)
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 32)
	if err != nil || n <= 0 {
		return 0, false
	}
	return int32(n), true
}

func alive(fsys FS, pid int32) bool {
	_, err := fsys.Stat(path.Join("proc", strconv.Itoa(int(pid))))
	return err == nil
}

func appPIDs(fsys FS, home string) map[string][]int32 {
	out := map[string][]int32{}
	entries, err := fsys.ReadDir(path.Join(home, "pids"))
	if err != nil {
		return out
	}
	for _, e := range entries {
		base, ok := strings.CutSuffix(e.Name(), ".pid")
		if !ok {
			continue
		}
		i := strings.LastIndexByte(base, '-')
		if i <= 0 {
			continue
		}
		if _, err := strconv.Atoi(base[i+1:]); err != nil {
			continue
		}
		if pid, ok := readPID(fsys, path.Join(home, "pids", e.Name())); ok && alive(fsys, pid) {
			out[base[:i]] = append(out[base[:i]], pid)
		}
	}
	return out
}

func PM2(fsys FS) []model.PM2App {
	var out []model.PM2App
	for _, h := range pm2Homes(fsys) {
		b, err := fsys.ReadFile(path.Join(h.dir, "dump.pm2"))
		if err != nil {
			continue
		}
		var apps []pm2Dump
		if json.Unmarshal(b, &apps) != nil {
			continue
		}
		daemonPID, ok := readPID(fsys, path.Join(h.dir, "pm2.pid"))
		daemon := ok && alive(fsys, daemonPID)
		pids := appPIDs(fsys, h.dir)
		for _, a := range apps {
			n := 1
			if f, ok := a.Instances.(float64); ok && f > 1 {
				n = int(f)
			}
			out = append(out, model.PM2App{Name: a.Name, Owner: h.owner, Home: "/" + h.dir, Script: a.Script, Cwd: a.Cwd, Instances: n, DaemonRunning: daemon, PIDs: pids[a.Name]})
		}
	}
	return out
}

func PM2Aliases(apps []model.PM2App) map[int32]string {
	out := map[int32]string{}
	for _, a := range apps {
		for _, pid := range a.PIDs {
			out[pid] = "pm2:" + a.Name
		}
	}
	return out
}
