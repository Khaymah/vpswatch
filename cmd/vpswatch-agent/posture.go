package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/checks"
	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/inventory"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	sitesEvery     = 5 * time.Minute
	postureEvery   = 30 * time.Minute
	updatesEvery   = 6 * time.Hour
	siteWorkers    = 4
	loginsFile     = "logins.json"
	newLoginFor    = 24 * time.Hour
	maxKnownLogins = 2000
)

type postureState struct {
	mu        sync.Mutex
	posture   model.Posture
	updatesAt time.Time
	crashAt   time.Time
	accountAt time.Time
	client    *http.Client
	runner    inventory.Runner
}

type knownLogins struct {
	Seeded bool                 `json:"seeded"`
	Seen   map[string]time.Time `json:"seen"`
}

func (a *agent) currentPosture() model.Posture {
	a.post.mu.Lock()
	defer a.post.mu.Unlock()
	return a.post.posture
}

func (a *agent) runSites(ctx context.Context) {
	every(ctx, 70*time.Second, sitesEvery, func(now time.Time) {
		if !a.conf().Checks.Sites {
			a.post.mu.Lock()
			a.post.posture.SitesOn, a.post.posture.Sites, a.post.posture.SitesAt = false, nil, time.Time{}
			a.post.mu.Unlock()
			return
		}
		targets := checks.Targets(a.view.Inventory().Vhosts)
		results := make([]model.SiteCheck, len(targets))
		var wg sync.WaitGroup
		sem := make(chan struct{}, siteWorkers)
		for i, t := range targets {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				results[i] = checks.CheckSite(ctx, a.post.client, t, now)
			}()
		}
		wg.Wait()
		a.post.mu.Lock()
		prev := map[string]model.SiteCheck{}
		for _, s := range a.post.posture.Sites {
			prev[s.Domain] = s
		}
		for i := range results {
			r := &results[i]
			if r.OK {
				continue
			}
			if p, ok := prev[r.Domain]; ok && !p.OK {
				r.FailingFor, r.Since = p.FailingFor+1, p.Since
			} else {
				r.FailingFor, r.Since = 1, now
			}
		}
		a.post.posture.SitesOn, a.post.posture.Sites, a.post.posture.SitesAt = true, results, now
		a.post.mu.Unlock()
	})
}

func (a *agent) backupSubjects() []checks.BackupSubject {
	seen := map[string]bool{}
	var out []checks.BackupSubject
	add := func(kind, name string) {
		if name != "" && !seen[kind+name] && len(out) < 200 {
			seen[kind+name] = true
			out = append(out, checks.BackupSubject{Kind: kind, Name: name})
		}
	}
	for _, v := range a.view.Inventory().Vhosts {
		if v.Root != "" && len(v.ServerNames) > 0 && v.ServerNames[0] != "_" {
			add("site", v.ServerNames[0])
		}
	}
	for _, d := range a.view.FileAudit().Databases {
		if !d.System && d.Engine == "mysql" {
			add("database", d.Name)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind+out[i].Name < out[j].Kind+out[j].Name })
	return out
}

func (a *agent) newLogins(now time.Time, accepted []string) []model.LoginSource {
	file := a.stateFile(loginsFile)
	known := knownLogins{Seen: map[string]time.Time{}}
	if file != "" {
		if b, err := os.ReadFile(file); err == nil {
			_ = json.Unmarshal(b, &known)
			if known.Seen == nil {
				known.Seen = map[string]time.Time{}
			}
		}
	}
	for _, addr := range accepted {
		if _, ok := known.Seen[addr]; ok {
			continue
		}
		if len(known.Seen) >= maxKnownLogins {
			oldest, at := "", now
			for a, t := range known.Seen {
				if oldest == "" || t.Before(at) {
					oldest, at = a, t
				}
			}
			delete(known.Seen, oldest)
		}
		first := now
		if !known.Seeded {
			first = time.Unix(1, 0)
		}
		known.Seen[addr] = first
	}
	known.Seeded = true
	if file != "" {
		if b, err := json.Marshal(known); err == nil {
			if err := config.WriteAtomic(file, b); err != nil {
				slog.Warn("known logins not saved", "err", err)
			}
		}
	}
	out := []model.LoginSource{}
	for addr, first := range known.Seen {
		if now.Sub(first) < newLoginFor {
			out = append(out, model.LoginSource{Address: addr, Count: 1})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out
}

func (a *agent) collectPosture(ctx context.Context, now time.Time) {
	fsys := inventory.DirFS(a.cfg.Agent.ProcRoot)
	inv, snap, conf := a.view.Inventory(), a.view.Snapshot(), a.conf()
	var listens []analyze.ListenAddr
	for _, l := range checks.Listening(fsys) {
		listens = append(listens, analyze.ListenAddr{Address: l.Addr.String(), Port: l.Port, Public: l.Public})
	}
	p := model.Posture{At: now}
	p.Exposed = analyze.Exposure(listens, snap.Groups, a.view.Apps())
	p.Firewall = checks.Firewall(fsys, inv.Units)
	p.SSH.ConfigKnown, p.SSH.PasswordLogin, p.SSH.RootLogin = checks.SSHConfig(fsys)
	if logins, ok := checks.SSHLogins(ctx, a.post.runner); ok {
		p.SSH.LogKnown, p.SSH.Failed24h, p.SSH.TopSources = true, logins.Failed, logins.Sources
		p.SSH.Accepted24h, p.SSH.AcceptedPassword = logins.AcceptedTotal, logins.AcceptedPassword
		p.SSH.NewLogins = a.newLogins(now, logins.Accepted)
	}
	dirs := append(append([]string{}, checks.DefaultBackupDirs...), conf.Checks.BackupDirs...)
	p.Backups = checks.Backups(fsys, dirs, a.backupSubjects(), inv.Cron)
	roots := map[string]string{}
	for _, v := range inv.Vhosts {
		if v.Root != "" && len(v.ServerNames) > 0 {
			roots[v.ServerNames[0]] = v.Root
		}
	}
	p.Hygiene = checks.Hygiene(fsys, roots)
	p.CertRenewer = checks.RenewalFound(inv, a.layout.Panel)
	p.CertRenews = p.CertRenewer != ""
	p.Journal = checks.Journal(ctx, a.post.runner, inv.Cron, redactLine)
	a.post.mu.Lock()
	updatesDue := now.Sub(a.post.updatesAt) >= updatesEvery
	prev := a.post.posture
	a.post.mu.Unlock()
	p.Updates = prev.Updates
	if updatesDue {
		p.Updates = checks.Updates(ctx, fsys, a.post.runner)
	}
	a.post.mu.Lock()
	p.Sites, p.SitesAt, p.SitesOn = a.post.posture.Sites, a.post.posture.SitesAt, a.post.posture.SitesOn
	a.post.posture = p
	if updatesDue {
		a.post.updatesAt = now
	}
	crashSince, accountSince := a.post.crashAt, a.post.accountAt
	if p.Journal.KernelKnown {
		a.post.crashAt = journalCutoff(crashSince, now, newestCrash(p.Journal))
	} else {
		crashSince = time.Time{}
	}
	if p.Journal.SecurityKnown {
		a.post.accountAt = journalCutoff(accountSince, now, newestAccount(p.Journal))
	} else {
		accountSince = time.Time{}
	}
	a.post.mu.Unlock()
	for _, e := range journalEvents(p.Journal, crashSince, accountSince) {
		a.emit(e)
	}
	slog.Info("security checks done", "exposed", len(p.Exposed), "hygiene", len(p.Hygiene), "backup_files", p.Backups.Files, "duration_ms", time.Since(now).Milliseconds())
}

func (a *agent) runPosture(ctx context.Context) {
	every(ctx, 100*time.Second, postureEvery, func(now time.Time) { a.collectPosture(ctx, now) })
}

func (a *agent) postureHandlers(h map[string]ipc.Handler) {
	h[ipc.MethodPostureGet] = func(context.Context, json.RawMessage) (any, error) {
		p := a.currentPosture()
		if p.Sites == nil {
			p.Sites = []model.SiteCheck{}
		}
		if p.Exposed == nil {
			p.Exposed = []model.ExposedPort{}
		}
		if p.Hygiene == nil {
			p.Hygiene = []model.HygieneFinding{}
		}
		return p, nil
	}
}

func journalCutoff(prev, start, newest time.Time) time.Time {
	if prev.IsZero() {
		prev = start
	}
	if newest.After(prev) {
		return newest
	}
	return prev
}

func newestCrash(j model.JournalState) time.Time {
	var t time.Time
	for _, c := range j.Crashes {
		if c.Kind == model.CrashOOM && c.LastAt.After(t) {
			t = c.LastAt
		}
	}
	return t
}

func newestAccount(j model.JournalState) time.Time {
	var t time.Time
	for _, c := range j.Accounts {
		if c.At.After(t) {
			t = c.At
		}
	}
	return t
}

func journalEvents(j model.JournalState, crashSince, accountSince time.Time) []model.Event {
	var out []model.Event
	for _, c := range j.Crashes {
		if crashSince.IsZero() || c.Kind != model.CrashOOM || !c.LastAt.After(crashSince) {
			continue
		}
		out = append(out, model.Event{At: c.LastAt, Kind: model.EventProcessKilled, Severity: model.SeverityWarning, GroupKey: c.Process, Detail: "out of memory: the kernel killed " + c.Process,
			Text: model.Text{AR: "نفدت الذاكرة فأوقف النظام العملية " + c.Process, EN: "Out of memory: the kernel killed " + c.Process}})
	}
	for _, c := range j.Accounts {
		if accountSince.IsZero() || !c.At.After(accountSince) {
			continue
		}
		e := model.Event{At: c.At, Kind: model.EventAccountAdded, Severity: model.SeverityWarning, GroupKey: c.User}
		if c.Kind == model.AccountAdmin {
			e.Detail = "account " + c.User + " added to admin group " + c.Group
			e.Text = model.Text{AR: "أُضيف الحساب " + c.User + " إلى مجموعة المدراء " + c.Group, EN: "Account " + c.User + " was added to the admin group " + c.Group}
		} else {
			e.Detail = "new account " + c.User
			e.Text = model.Text{AR: "أُنشئ حساب جديد: " + c.User, EN: "New account created: " + c.User}
		}
		out = append(out, e)
	}
	return out
}
