package inventory

import (
	"sort"
	"strings"
)

const (
	PanelAuto    = "auto"
	PanelNone    = "none"
	PanelAAPanel = "aapanel"
)

type Layout struct {
	Panel         string   `json:"panel"`
	NginxConfDirs []string `json:"nginx_conf_dirs"`
	FileRoots     []string `json:"file_roots"`
	WatchPaths    []string `json:"watch_paths"`
}

type LayoutOverrides struct {
	Panel         string
	NginxConfDirs []string
	FileRoots     []string
	WatchPaths    []string
}

var DefaultNginxConfDirs = []string{"/etc/nginx/sites-enabled", "/etc/nginx/conf.d"}

type panelDef struct {
	name   string
	marker string
	layout Layout
}

var panels = []panelDef{{
	name:   PanelAAPanel,
	marker: "www/server/panel",
	layout: Layout{
		NginxConfDirs: []string{"/www/server/panel/vhost/nginx"},
		FileRoots:     []string{"/www/wwwroot", "/www/wwwlogs", "/www/backup", "/www/server/data"},
		WatchPaths:    []string{"/www/wwwroot", "/www/server/panel/vhost"},
	},
}}

func KnownPanel(name string) bool {
	if name == "" || name == PanelAuto || name == PanelNone {
		return true
	}
	for _, p := range panels {
		if p.name == name {
			return true
		}
	}
	return false
}

func DetectLayout(fsys FS, o LayoutOverrides) Layout {
	l := Layout{Panel: PanelNone}
	var found *panelDef
	switch o.Panel {
	case PanelNone:
	case "", PanelAuto:
		for i := range panels {
			if fi, err := fsys.Stat(panels[i].marker); err == nil && fi.IsDir() {
				found = &panels[i]
				break
			}
		}
	default:
		for i := range panels {
			if panels[i].name == o.Panel {
				found = &panels[i]
			}
		}
	}
	l.NginxConfDirs = append(l.NginxConfDirs, DefaultNginxConfDirs...)
	if found != nil {
		l.Panel = found.name
		l.NginxConfDirs = append(l.NginxConfDirs, found.layout.NginxConfDirs...)
		l.FileRoots = append(l.FileRoots, found.layout.FileRoots...)
		l.WatchPaths = append(l.WatchPaths, found.layout.WatchPaths...)
	}
	if len(o.NginxConfDirs) > 0 {
		l.NginxConfDirs = o.NginxConfDirs
	}
	l.FileRoots = uniquePaths(append(l.FileRoots, o.FileRoots...))
	l.WatchPaths = uniquePaths(append(l.WatchPaths, o.WatchPaths...))
	l.NginxConfDirs = uniquePaths(l.NginxConfDirs)
	return l
}

func uniquePaths(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, p := range in {
		p = "/" + strings.Trim(p, "/")
		if p == "/" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}
