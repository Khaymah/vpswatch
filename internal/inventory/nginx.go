package inventory

import (
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

type directive struct {
	name     string
	args     []string
	children []directive
}

func tokenize(src string) []string {
	var toks []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch c {
		case '#':
			flush()
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case '"', '\'':
			flush()
			j := i + 1
			for j < len(src) && src[j] != c {
				j++
			}
			toks = append(toks, src[i+1:min(j, len(src))])
			i = j
		case ';', '{', '}':
			flush()
			toks = append(toks, string(c))
		case ' ', '\t', '\n', '\r':
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return toks
}

func parseBlock(toks []string, i int) ([]directive, int) {
	var out []directive
	var cur []string
	for i < len(toks) {
		t := toks[i]
		i++
		switch t {
		case ";":
			if len(cur) > 0 {
				out = append(out, directive{name: cur[0], args: cur[1:]})
			}
			cur = nil
		case "{":
			var kids []directive
			kids, i = parseBlock(toks, i)
			if len(cur) > 0 {
				out = append(out, directive{name: cur[0], args: cur[1:], children: kids})
			}
			cur = nil
		case "}":
			return out, i
		default:
			cur = append(cur, t)
		}
	}
	return out, i
}

func parseNginx(src string) []directive {
	d, _ := parseBlock(tokenize(src), 0)
	return d
}

func walk(ds []directive, fn func(d directive)) {
	for _, d := range ds {
		fn(d)
		walk(d.children, fn)
	}
}

func upstreamsOf(ds []directive) map[string][]string {
	out := map[string][]string{}
	walk(ds, func(d directive) {
		if d.name != "upstream" || len(d.args) == 0 {
			return
		}
		for _, c := range d.children {
			if c.name == "server" && len(c.args) > 0 {
				out[d.args[0]] = append(out[d.args[0]], c.args[0])
			}
		}
	})
	return out
}

func portOf(target string) (uint16, bool) {
	if strings.HasPrefix(target, "unix:") {
		return 0, false
	}
	if !strings.Contains(target, "://") {
		target = "http://" + target
	}
	u, err := url.Parse(target)
	if err != nil || u.Port() == "" {
		return 0, false
	}
	p, err := strconv.ParseUint(u.Port(), 10, 16)
	return uint16(p), err == nil
}

func hostOf(target string) string {
	if !strings.Contains(target, "://") {
		return target
	}
	u, err := url.Parse(target)
	if err != nil {
		return target
	}
	return u.Host
}

func Vhosts(fsys FS, confDirs []string) []model.Vhost {
	type file struct {
		name string
		ds   []directive
	}
	var files []file
	ups := map[string][]string{}
	if len(confDirs) == 0 {
		confDirs = DefaultNginxConfDirs
	}
	for _, abs := range confDirs {
		dir := strings.Trim(abs, "/")
		anyName := strings.HasSuffix(dir, "sites-enabled")
		entries, err := fsys.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || (!anyName && !strings.HasSuffix(e.Name(), ".conf")) {
				continue
			}
			name := path.Join(dir, e.Name())
			b, err := fsys.ReadFile(name)
			if err != nil {
				continue
			}
			ds := parseNginx(string(b))
			for k, v := range upstreamsOf(ds) {
				ups[k] = append(ups[k], v...)
			}
			files = append(files, file{name, ds})
		}
	}
	var out []model.Vhost
	for _, f := range files {
		walk(f.ds, func(d directive) {
			if d.name == "server" && len(d.children) > 0 {
				out = append(out, vhostOf(fsys, "/"+f.name, d.children, ups))
			}
		})
	}
	return out
}

func vhostOf(fsys FS, file string, ds []directive, ups map[string][]string) model.Vhost {
	v := model.Vhost{File: file}
	ports := map[uint16]struct{}{}
	walk(ds, func(d directive) {
		switch d.name {
		case "server_name":
			for _, name := range d.args {
				if clean := model.PlainText(name, 253); clean != "" {
					v.ServerNames = append(v.ServerNames, clean)
				}
			}
		case "listen":
			if len(d.args) > 0 {
				v.Listen = append(v.Listen, d.args[0])
			}
		case "root":
			if v.Root == "" && len(d.args) > 0 {
				v.Root = d.args[0]
			}
		case "access_log":
			if v.AccessLog == "" && len(d.args) > 0 && d.args[0] != "off" {
				v.AccessLog = d.args[0]
			}
		case "error_log":
			if v.ErrorLog == "" && len(d.args) > 0 && strings.HasPrefix(d.args[0], "/") {
				v.ErrorLog = d.args[0]
			}
		case "proxy_pass", "fastcgi_pass", "uwsgi_pass", "grpc_pass":
			if len(d.args) == 0 {
				return
			}
			target := d.args[0]
			v.Upstreams = append(v.Upstreams, target)
			targets := []string{target}
			if servers, ok := ups[hostOf(target)]; ok {
				targets = servers
			}
			for _, t := range targets {
				if p, ok := portOf(t); ok {
					ports[p] = struct{}{}
				}
			}
		}
	})
	for p := range ports {
		v.UpstreamPorts = append(v.UpstreamPorts, p)
	}
	sort.Slice(v.UpstreamPorts, func(i, j int) bool { return v.UpstreamPorts[i] < v.UpstreamPorts[j] })
	logPath := v.AccessLog
	if logPath == "" {
		logPath = "/var/log/nginx/access.log"
	}
	if fi, err := fsys.Stat(strings.TrimPrefix(logPath, "/")); err == nil {
		v.LastRequestAt = fi.ModTime()
	}
	return v
}
