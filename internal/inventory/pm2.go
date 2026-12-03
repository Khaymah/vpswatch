package inventory

import (
	"encoding/json"
	"path"

	"github.com/Khaymah/vpswatch/internal/model"
)

type pm2Dump struct {
	Name      string `json:"name"`
	Script    string `json:"pm_exec_path"`
	Cwd       string `json:"pm_cwd"`
	Instances any    `json:"instances"`
}

func PM2(fsys FS) []model.PM2App {
	homes := []struct{ owner, dir string }{{"root", "root"}}
	if entries, err := fsys.ReadDir("home"); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				homes = append(homes, struct{ owner, dir string }{e.Name(), path.Join("home", e.Name())})
			}
		}
	}
	var out []model.PM2App
	for _, h := range homes {
		b, err := fsys.ReadFile(path.Join(h.dir, ".pm2/dump.pm2"))
		if err != nil {
			continue
		}
		var apps []pm2Dump
		if json.Unmarshal(b, &apps) != nil {
			continue
		}
		for _, a := range apps {
			n := 1
			if f, ok := a.Instances.(float64); ok && f > 1 {
				n = int(f)
			}
			out = append(out, model.PM2App{Name: a.Name, Owner: h.owner, Script: a.Script, Cwd: a.Cwd, Instances: n})
		}
	}
	return out
}
