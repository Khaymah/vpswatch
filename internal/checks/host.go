package checks

import (
	"context"
	"errors"
	"net/netip"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/inventory"
	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	maxSources        = 5
	journalLines      = "40000"
	maxTrackedSources = 5000
	maxJournal        = 8 << 20
	maxBackupScan     = 5000
	maxHygiene        = 50
	maxRootScan       = 2000
)

func firstValue(fsys inventory.FS, file string, depth int, seen map[string]string) {
	if depth > 3 {
		return
	}
	b, err := fsys.ReadFile(file)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		key := strings.ToLower(f[0])
		switch key {
		case "match":
			return
		case "include":
			for _, pattern := range f[1:] {
				pattern = strings.TrimPrefix(pattern, "/")
				if !strings.HasPrefix(pattern, "etc/ssh/") {
					pattern = path.Join("etc/ssh", pattern)
				}
				dir, glob := path.Split(pattern)
				entries, err := fsys.ReadDir(strings.TrimSuffix(dir, "/"))
				if err != nil {
					continue
				}
				var names []string
				for _, e := range entries {
					if ok, _ := path.Match(glob, e.Name()); ok && !e.IsDir() {
						names = append(names, e.Name())
					}
				}
				sort.Strings(names)
				for _, n := range names {
					firstValue(fsys, path.Join(dir, n), depth+1, seen)
				}
			}
		case "passwordauthentication", "permitrootlogin":
			if _, ok := seen[key]; !ok {
				seen[key] = strings.ToLower(f[1])
			}
		}
	}
}

func SSHConfig(fsys inventory.FS) (known, passwordLogin bool, rootLogin string) {
	if _, err := fsys.Stat("etc/ssh/sshd_config"); err != nil {
		return false, false, ""
	}
	seen := map[string]string{}
	firstValue(fsys, "etc/ssh/sshd_config", 0, seen)
	passwordLogin = seen["passwordauthentication"] != "no"
	rootLogin = seen["permitrootlogin"]
	if rootLogin == "" {
		rootLogin = "prohibit-password"
	}
	if rootLogin == "without-password" {
		rootLogin = "prohibit-password"
	}
	return true, passwordLogin, rootLogin
}

var (
	failedRe   = regexp.MustCompile(`^(?:Failed password for|Invalid user) .* from (\S+) port \d+(?: ssh2)?$`)
	acceptedRe = regexp.MustCompile(`^Accepted (password|publickey|keyboard-interactive\S*) for \S+ from (\S+) port \d+ ssh2`)
)

type Logins struct {
	Failed           int
	Sources          []model.LoginSource
	Accepted         []string
	AcceptedTotal    int
	AcceptedPassword int
}

func ParseLogins(log string) Logins {
	var out Logins
	bySource := map[string]int{}
	accepted := map[string]bool{}
	for _, line := range strings.Split(log, "\n") {
		line = strings.TrimSpace(line)
		if m := acceptedRe.FindStringSubmatch(line); m != nil {
			if _, err := netip.ParseAddr(m[2]); err != nil {
				continue
			}
			out.AcceptedTotal++
			if m[1] == "password" {
				out.AcceptedPassword++
			}
			accepted[m[2]] = true
			continue
		}
		if m := failedRe.FindStringSubmatch(line); m != nil {
			if _, err := netip.ParseAddr(m[1]); err != nil {
				continue
			}
			out.Failed++
			if len(bySource) < maxTrackedSources || bySource[m[1]] > 0 {
				bySource[m[1]]++
			}
		}
	}
	for a, n := range bySource {
		out.Sources = append(out.Sources, model.LoginSource{Address: a, Count: n})
	}
	sort.Slice(out.Sources, func(i, j int) bool {
		if out.Sources[i].Count != out.Sources[j].Count {
			return out.Sources[i].Count > out.Sources[j].Count
		}
		return out.Sources[i].Address < out.Sources[j].Address
	})
	if len(out.Sources) > maxSources {
		out.Sources = out.Sources[:maxSources]
	}
	for a := range accepted {
		out.Accepted = append(out.Accepted, a)
	}
	sort.Strings(out.Accepted)
	return out
}

func SSHLogins(ctx context.Context, r inventory.Runner) (Logins, bool) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	b, err := r.Run(cctx, "journalctl", "-u", "ssh", "-u", "sshd", "--since", "-24h", "-n", journalLines, "-o", "cat", "--no-pager", "-q")
	if err != nil {
		return Logins{}, false
	}
	if len(b) > maxJournal {
		b = b[len(b)-maxJournal:]
	}
	return ParseLogins(string(b)), true
}

func Firewall(fsys inventory.FS, units []model.Unit) model.FirewallState {
	active := map[string]bool{}
	for _, u := range units {
		if u.ActiveState == "active" {
			active[u.Name] = true
		}
	}
	if b, err := fsys.ReadFile("etc/ufw/ufw.conf"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "ENABLED="); ok {
				return model.FirewallState{Known: true, Active: strings.Trim(v, `"'`) == "yes" && active["ufw.service"], Name: "ufw"}
			}
		}
	}
	for _, name := range []string{"firewalld", "nftables", "iptables", "netfilter-persistent"} {
		if active[name+".service"] {
			return model.FirewallState{Known: true, Active: true, Name: name}
		}
	}
	return model.FirewallState{Known: len(units) > 0}
}

var eolDates = map[string]string{
	"ubuntu:16.04": "2021-04-30", "ubuntu:18.04": "2023-05-31", "ubuntu:20.04": "2025-05-31", "ubuntu:22.04": "2027-06-01", "ubuntu:24.04": "2029-05-31",
	"debian:9": "2022-06-30", "debian:10": "2024-06-30", "debian:11": "2026-08-31", "debian:12": "2028-06-30", "debian:13": "2030-06-30",
	"centos:7": "2024-06-30", "centos:8": "2021-12-31", "almalinux:8": "2029-05-31", "almalinux:9": "2032-05-31", "rocky:8": "2029-05-31", "rocky:9": "2032-05-31",
	"alpine:3.18": "2025-05-09", "alpine:3.19": "2025-11-01", "alpine:3.20": "2026-04-01", "alpine:3.21": "2026-11-01",
}

func osID(fsys inventory.FS) (id, version, pretty string) {
	b, err := fsys.ReadFile("etc/os-release")
	if err != nil {
		if b, err = fsys.ReadFile("usr/lib/os-release"); err != nil {
			return "", "", ""
		}
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"'`)
		switch k {
		case "ID":
			id = strings.ToLower(v)
		case "VERSION_ID":
			version = v
		case "PRETTY_NAME":
			pretty = model.PlainText(v, 80)
		}
	}
	return id, version, pretty
}

func eolOf(id, version string) (time.Time, bool) {
	for _, v := range []string{version, majorMinor(version), strings.SplitN(version, ".", 2)[0]} {
		if d, ok := eolDates[id+":"+v]; ok {
			t, err := time.Parse("2006-01-02", d)
			return t, err == nil
		}
	}
	return time.Time{}, false
}

func majorMinor(v string) string {
	p := strings.Split(v, ".")
	if len(p) >= 2 {
		return p[0] + "." + p[1]
	}
	return v
}

func kernelNewer(fsys inventory.FS) bool {
	running, err := fsys.ReadFile("proc/sys/kernel/osrelease")
	if err != nil {
		return false
	}
	cur := strings.TrimSpace(string(running))
	entries, err := fsys.ReadDir("boot")
	if err != nil {
		return false
	}
	var curMod, newest time.Time
	for _, e := range entries {
		v, ok := strings.CutPrefix(e.Name(), "vmlinuz-")
		if !ok {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		if v == cur {
			curMod = fi.ModTime()
		} else if fi.ModTime().After(newest) {
			newest = fi.ModTime()
		}
	}
	return !curMod.IsZero() && newest.After(curMod)
}

func ParseApt(out string) (pending, security int) {
	for _, line := range strings.Split(out, "\n") {
		name, rest, ok := strings.Cut(line, "/")
		if !ok || name == "" || strings.Contains(name, " ") || !strings.Contains(rest, "[upgradable") {
			continue
		}
		pending++
		suite, _, _ := strings.Cut(rest, " ")
		if strings.Contains(suite, "-security") {
			security++
		}
	}
	return pending, security
}

func Updates(ctx context.Context, fsys inventory.FS, r inventory.Runner) model.UpdateState {
	id, version, pretty := osID(fsys)
	st := model.UpdateState{OS: pretty, KernelNewer: kernelNewer(fsys)}
	st.EOL, st.EOLKnown = eolOf(id, version)
	for _, f := range []string{"run/reboot-required", "var/run/reboot-required"} {
		if _, err := fsys.Stat(f); err == nil {
			st.RebootRequired = true
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	has := func(paths ...string) bool {
		for _, p := range paths {
			if _, err := fsys.Stat(p); err == nil {
				return true
			}
		}
		return false
	}
	switch {
	case has("usr/bin/apt"):
		if b, err := r.Run(cctx, "apt", "list", "--upgradable"); err == nil {
			st.Known, st.Manager, st.SecurityKnown = true, "apt", true
			st.Pending, st.Security = ParseApt(string(b))
		}
	case has("usr/bin/dnf"):
		rpmUpdates(cctx, r, "dnf", &st)
	case has("usr/bin/yum"):
		rpmUpdates(cctx, r, "yum", &st)
		if id == "centos" {
			st.SecurityKnown = false
		}
	case has("sbin/apk", "usr/sbin/apk"):
		if b, err := r.Run(cctx, "apk", "version", "-l", "<"); err == nil {
			st.Known, st.Manager = true, "apk"
			st.Pending = ParseApk(string(b))
		}
	}
	return st
}

const rpmUpdatesExit = 100

func exitCode(err error) int {
	var ec interface{ ExitCode() int }
	if errors.As(err, &ec) {
		return ec.ExitCode()
	}
	return -1
}

func rpmUpdates(ctx context.Context, r inventory.Runner, bin string, st *model.UpdateState) {
	b, err := r.Run(ctx, bin, "-q", "-C", "check-update")
	if err != nil && exitCode(err) != rpmUpdatesExit {
		return
	}
	st.Known, st.Manager, st.Pending = true, bin, ParseRPMUpdates(string(b))
	if b, err := r.Run(ctx, bin, "-q", "-C", "updateinfo", "list", "security"); err == nil {
		st.Security, st.SecurityKnown = ParseRPMSecurity(string(b)), true
	}
}

func ParseRPMUpdates(out string) int {
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Obsoleting") {
			break
		}
		f := strings.Fields(line)
		if len(f) == 3 && strings.Contains(f[0], ".") && !strings.HasSuffix(f[0], ":") && line[0] != ' ' {
			n++
		}
	}
	return n
}

func ParseRPMSecurity(out string) int {
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && strings.Contains(f[1], "Sec") {
			seen[f[2]] = true
		}
	}
	return len(seen)
}

func ParseApk(out string) int {
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[1] == "<" {
			n++
		}
	}
	return n
}

var (
	archiveExts       = []string{".tar.gz", ".tgz", ".tar.zst", ".tar.bz2", ".tar.xz", ".tar", ".zip", ".7z", ".sql.gz", ".sql.zst", ".sql", ".dump", ".bak", ".gz"}
	backupTools       = []string{"mysqldump", "pg_dump", "pg_dumpall", "mongodump", "restic", "borg", "rclone", "rsync", "duplicity", "tar "}
	DefaultBackupDirs = []string{"/www/backup", "/var/backups", "/backup", "/backups", "/root/backups", "/home/backup", "/srv/backup"}
)

func isArchive(name string) bool {
	low := strings.ToLower(name)
	for _, ext := range archiveExts {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

func isDump(name string) bool {
	low := strings.ToLower(name)
	for _, ext := range []string{".tar.gz", ".tgz", ".tar", ".zip", ".7z", ".sql.gz", ".sql", ".dump", ".bak"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

type backupFile struct {
	path  string
	name  string
	at    time.Time
	bytes uint64
}

func scanBackups(fsys inventory.FS, dir string, depth int, budget *int, out *[]backupFile) {
	if depth > 3 || *budget <= 0 {
		return
	}
	entries, err := fsys.ReadDir(strings.TrimPrefix(dir, "/"))
	if err != nil {
		return
	}
	for _, e := range entries {
		if *budget <= 0 {
			return
		}
		*budget--
		full := path.Join(dir, e.Name())
		if e.IsDir() {
			scanBackups(fsys, full, depth+1, budget, out)
			continue
		}
		if !isArchive(e.Name()) {
			continue
		}
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		*out = append(*out, backupFile{path: full, name: strings.ToLower(e.Name()), at: fi.ModTime(), bytes: uint64(fi.Size())})
	}
}

func mentions(file, target string) bool {
	target = strings.ToLower(target)
	if len(target) < 3 {
		return false
	}
	for i := strings.Index(file, target); i >= 0; {
		before := i == 0 || !isWord(file[i-1])
		after := i+len(target) == len(file) || !isWord(file[i+len(target)])
		if before && after {
			return true
		}
		next := strings.Index(file[i+1:], target)
		if next < 0 {
			break
		}
		i += 1 + next
	}
	return false
}

func isWord(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

func sqlish(f backupFile) bool {
	return strings.Contains(f.name, ".sql") || strings.HasSuffix(f.name, ".dump") || strings.HasPrefix(f.name, "db_") || strings.Contains(f.path, "/database/")
}

type BackupSubject struct {
	Kind string
	Name string
}

func Backups(fsys inventory.FS, dirs []string, subjects []BackupSubject, cron []model.CronEntry) model.BackupState {
	st := model.BackupState{Dirs: []string{}, Targets: []model.BackupTarget{}, Tools: []string{}}
	var files []backupFile
	budget := maxBackupScan
	for _, d := range dirs {
		before := len(files)
		scanBackups(fsys, d, 0, &budget, &files)
		if len(files) > before {
			st.Dirs = append(st.Dirs, d)
		}
	}
	st.Files = len(files)
	sort.Slice(files, func(i, j int) bool { return files[i].at.After(files[j].at) })
	for _, s := range subjects {
		t := model.BackupTarget{Kind: s.Kind, Name: s.Name}
		alt := strings.ReplaceAll(s.Name, ".", "_")
		for _, f := range files {
			if sqlish(f) != (s.Kind == "database") || (!mentions(f.name, s.Name) && !mentions(f.name, alt)) {
				continue
			}
			t.Count++
			switch t.Count {
			case 1:
				t.LastAt, t.LastBytes, t.File = f.at, f.bytes, f.path
			case 2:
				t.PrevBytes = f.bytes
			}
		}
		st.Targets = append(st.Targets, t)
	}
	tools := map[string]bool{}
	for _, c := range cron {
		for _, tool := range backupTools {
			if strings.Contains(c.Command, tool) {
				tools[strings.TrimSpace(tool)] = true
			}
		}
	}
	for t := range tools {
		st.Tools = append(st.Tools, t)
	}
	sort.Strings(st.Tools)
	return st
}

func Hygiene(fsys inventory.FS, roots map[string]string) []model.HygieneFinding {
	out := []model.HygieneFinding{}
	sites := make([]string, 0, len(roots))
	for s := range roots {
		sites = append(sites, s)
	}
	sort.Strings(sites)
	seenRoot := map[string]bool{}
	for _, site := range sites {
		root := path.Clean(roots[site])
		if root == "/" || root == "." || seenRoot[root] || len(out) >= maxHygiene {
			continue
		}
		seenRoot[root] = true
		budget := maxRootScan
		var walk func(dir string, depth int)
		walk = func(dir string, depth int) {
			entries, err := fsys.ReadDir(strings.TrimPrefix(dir, "/"))
			if err != nil {
				return
			}
			for _, e := range entries {
				if budget <= 0 || len(out) >= maxHygiene {
					return
				}
				budget--
				name, full := e.Name(), path.Join(dir, e.Name())
				switch {
				case e.IsDir() && name == ".git" && depth == 0:
					out = append(out, model.HygieneFinding{Kind: model.HygieneGitInRoot, Path: full, Site: site})
				case e.IsDir() && depth < 1 && name != "node_modules" && name != "vendor" && !strings.HasPrefix(name, "."):
					walk(full, depth+1)
				case !e.IsDir() && (name == ".env" || strings.HasPrefix(name, ".env.")):
					if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o004 != 0 {
						out = append(out, model.HygieneFinding{Kind: model.HygieneEnvReadable, Path: full, Site: site})
					}
				case !e.IsDir() && depth == 0 && isDump(name):
					out = append(out, model.HygieneFinding{Kind: model.HygieneArchive, Path: full, Site: site})
				}
			}
		}
		walk(root, 0)
	}
	return out
}

func RenewalFound(inv model.Inventory, panel string) bool {
	if panel != "" && panel != "none" {
		return true
	}
	for _, t := range inv.Timers {
		if strings.Contains(t.Name, "certbot") || strings.Contains(t.Name, "acme") || strings.Contains(t.Name, "dehydrated") {
			return true
		}
	}
	for _, c := range inv.Cron {
		if strings.Contains(c.Command, "certbot") || strings.Contains(c.Command, "acme.sh") || strings.Contains(c.Command, "dehydrated") || strings.Contains(c.Command, "lego ") {
			return true
		}
	}
	for _, u := range inv.Units {
		if strings.HasPrefix(u.Name, "caddy") && u.ActiveState == "active" {
			return true
		}
	}
	return false
}
