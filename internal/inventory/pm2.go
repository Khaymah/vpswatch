package inventory

import (
	"encoding/json"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type pm2Dump struct {
	Name      string         `json:"name"`
	Script    string         `json:"pm_exec_path"`
	Cwd       string         `json:"pm_cwd"`
	Instances any            `json:"instances"`
	OutLog    string         `json:"pm_out_log_path"`
	ErrLog    string         `json:"pm_err_log_path"`
	Restarts  float64        `json:"restart_time"`
	Port      any            `json:"PORT"`
	Env       map[string]any `json:"env"`
}

func (d pm2Dump) port() uint16 {
	for _, v := range []any{d.Port, d.Env["PORT"]} {
		var n int
		switch x := v.(type) {
		case float64:
			n = int(x)
		case string:
			n, _ = strconv.Atoi(strings.TrimSpace(x))
		}
		if n > 0 && n < 65536 {
			return uint16(n)
		}
	}
	return 0
}

func lastWrite(fsys FS, paths ...string) time.Time {
	var last time.Time
	for _, p := range paths {
		if p == "" {
			continue
		}
		if fi, err := fsys.Stat(strings.TrimPrefix(p, "/")); err == nil && fi.Size() > 0 && fi.ModTime().After(last) {
			last = fi.ModTime()
		}
	}
	return last
}

const (
	maxPM2Apps  = 256
	maxPM2Name  = 64
	maxPM2Path  = 512
	maxRestarts = 1 << 30
)

type pm2Home struct {
	owner, dir string
	uid        uint32
}

func pm2Homes(fsys FS) []pm2Home {
	var homes []pm2Home
	add := func(owner, dir, parent string) {
		fi, err := fsys.Stat(dir)
		if err != nil || !fi.IsDir() {
			return
		}
		uid, ok := uidOf(fi)
		if !ok {
			return
		}
		if parent != "" {
			pfi, err := fsys.Stat(parent)
			if err != nil {
				return
			}
			if puid, ok := uidOf(pfi); !ok || puid != uid {
				return
			}
		}
		homes = append(homes, pm2Home{owner, dir, uid})
	}
	add("root", "root/.pm2", "")
	add("system", "etc/.pm2", "")
	if entries, err := fsys.ReadDir("home"); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				add(e.Name(), path.Join("home", e.Name(), ".pm2"), path.Join("home", e.Name()))
			}
		}
	}
	return homes
}

func readPID(fsys FS, name string) (int32, bool) {
	b, err := fsys.ReadFile(name)
	if err != nil || len(b) > 32 {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 32)
	if err != nil || n <= 1 {
		return 0, false
	}
	return int32(n), true
}

func ownedBy(fsys FS, pid int32, uid uint32) bool {
	fi, err := fsys.Stat(path.Join("proc", strconv.Itoa(int(pid))))
	if err != nil {
		return false
	}
	got, ok := uidOf(fi)
	return ok && got == uid
}

func appPIDs(fsys FS, h pm2Home) map[string][]int32 {
	out := map[string][]int32{}
	entries, err := fsys.ReadDir(path.Join(h.dir, "pids"))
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
		if pid, ok := readPID(fsys, path.Join(h.dir, "pids", e.Name())); ok && ownedBy(fsys, pid, h.uid) {
			out[base[:i]] = append(out[base[:i]], pid)
		}
	}
	return out
}

func PM2(fsys FS) []model.PM2App {
	var out []model.PM2App
	owners := map[string]map[string]bool{}
	for _, h := range pm2Homes(fsys) {
		b, err := fsys.ReadFile(path.Join(h.dir, "dump.pm2"))
		if err != nil {
			continue
		}
		var apps []pm2Dump
		if json.Unmarshal(b, &apps) != nil {
			continue
		}
		if len(apps) > maxPM2Apps {
			apps = apps[:maxPM2Apps]
		}
		var daemonSeen time.Time
		if fi, err := fsys.Stat(path.Join(h.dir, "pm2.pid")); err == nil {
			daemonSeen = fi.ModTime()
		}
		daemonPID, ok := readPID(fsys, path.Join(h.dir, "pm2.pid"))
		daemon := ok && ownedBy(fsys, daemonPID, h.uid)
		pids := appPIDs(fsys, h)
		for _, a := range apps {
			name := model.PlainText(a.Name, maxPM2Name)
			if name == "" {
				continue
			}
			n := 1
			if f, ok := a.Instances.(float64); ok && f > 1 && f <= maxPM2Apps {
				n = int(f)
			}
			restarts := 0
			if a.Restarts > 0 && a.Restarts < maxRestarts {
				restarts = int(a.Restarts)
			}
			out = append(out, model.PM2App{
				Name: name, Owner: h.owner, Home: "/" + h.dir, Script: model.PlainText(a.Script, maxPM2Path), Cwd: model.PlainText(a.Cwd, maxPM2Path), Instances: n,
				DaemonRunning: daemon, PIDs: pids[a.Name], Port: a.port(), Restarts: restarts,
				LastOutputAt: lastWrite(fsys, a.OutLog, a.ErrLog), DaemonSeenAt: daemonSeen,
				ErrLog: model.PlainText(a.ErrLog, maxPM2Path), OutLog: model.PlainText(a.OutLog, maxPM2Path), LogUID: h.uid,
			})
			if owners[name] == nil {
				owners[name] = map[string]bool{}
			}
			owners[name][h.owner] = true
		}
	}
	for i := range out {
		out[i].NameShared = len(owners[out[i].Name]) > 1
	}
	return out
}

func PM2Aliases(apps []model.PM2App) map[int32]string {
	out := map[int32]string{}
	for _, a := range apps {
		for _, pid := range a.PIDs {
			out[pid] = a.Key()
		}
	}
	return out
}
