package analyze

import (
	"path"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	DefaultUnusedAfter = 14 * 24 * time.Hour
	minProcessMemBytes = 30 * mib
)

type AppsInput struct {
	Now               time.Time
	Groups            []model.Group
	Stats             map[string]GroupStats
	Inventory         model.Inventory
	Traffic           map[string]model.Traffic
	Known             map[string]model.AppRecord
	HostMemTotalBytes uint64
	UnusedAfter       time.Duration
	BootAt            time.Time
}

const adminUnitsDir = "/etc/systemd/system/"

var systemUnits = []string{
	"systemd-", "ssh", "cron", "dbus", "polkit", "rsyslog", "snapd", "getty@", "serial-getty@", "user@", "networkd-dispatcher",
	"unattended-upgrades", "multipathd", "ModemManager", "udisks2", "accounts-daemon", "irqbalance", "chrony", "atd", "packagekit",
	"fwupd", "thermald", "qemu-guest-agent", "cloud-", "apport", "vpswatch-", "upower", "wpa_supplicant", "plymouth", "lvm2",
	"init.scope", "iscsid", "open-vm-tools", "vgauth", "rtkit", "acpid", "smartmontools", "uuidd", "NetworkManager", "ufw", "fail2ban", "auditd",
}

func isSystemUnit(name string) bool {
	for _, p := range systemUnits {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

type appBuilder struct {
	in     AppsInput
	apps   map[string]*model.App
	order  []string
	byPort map[uint16]string
	groups map[string]model.Group
}

func (b *appBuilder) add(a model.App) *model.App {
	if existing, ok := b.apps[a.ID]; ok {
		return existing
	}
	b.apps[a.ID] = &a
	b.order = append(b.order, a.ID)
	return b.apps[a.ID]
}

func (b *appBuilder) attachGroup(a *model.App, g model.Group) {
	a.GroupKeys = append(a.GroupKeys, g.Key)
	a.ProcCount += len(g.Procs)
	a.CPUPct += g.CPUPct
	a.Mem.AnonBytes += g.Mem.AnonBytes
	a.Mem.FileBytes += g.Mem.FileBytes
	a.Mem.SwapBytes += g.Mem.SwapBytes
	a.Mem.PSSBytes += g.Mem.PSSBytes
	if a.Runtime == "" || a.Runtime == model.KindUnknown {
		a.Runtime = g.Kind
	}
	if st, ok := b.in.Stats[g.Key]; ok {
		a.AvgCPUPct += st.AvgCPUPct
	}
	for _, p := range g.Ports {
		a.Ports = appendPort(a.Ports, p)
		b.byPort[p] = a.ID
	}
}

func appendPort(ports []uint16, p uint16) []uint16 {
	for _, x := range ports {
		if x == p {
			return ports
		}
	}
	return append(ports, p)
}

func Apps(in AppsInput) []model.App {
	if in.UnusedAfter <= 0 {
		in.UnusedAfter = DefaultUnusedAfter
	}
	b := &appBuilder{in: in, apps: map[string]*model.App{}, byPort: map[uint16]string{}, groups: map[string]model.Group{}}
	for _, g := range in.Groups {
		b.groups[g.Key] = g
	}
	b.fromPM2()
	b.fromUnits()
	b.fromProcesses()
	b.linkDomains()
	out := make([]model.App, 0, len(b.order))
	for _, id := range b.order {
		a := b.apps[id]
		b.finish(a)
		out = append(out, *a)
	}
	nameOwners(out)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].System != out[j].System {
			return !out[i].System
		}
		if out[i].Mem.AnonBytes != out[j].Mem.AnonBytes {
			return out[i].Mem.AnonBytes > out[j].Mem.AnonBytes
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (b *appBuilder) fromPM2() {
	for _, p := range b.in.Inventory.PM2 {
		lastOutput := p.LastOutputAt
		if lastOutput.After(b.in.Now) {
			lastOutput = b.in.Now
		}
		a := b.add(model.App{ID: p.Key(), Name: p.Name, Kind: model.AppKindPM2, Owner: p.Owner, Dir: p.Cwd, Restarts: p.Restarts, LastOutputAt: lastOutput})
		if p.Port != 0 {
			a.Ports = appendPort(a.Ports, p.Port)
			if _, taken := b.byPort[p.Port]; !taken {
				b.byPort[p.Port] = a.ID
			}
		}
		g, running := b.groups[p.Key()]
		switch {
		case running:
			a.State, a.StateReason = model.AppRunning, model.ReasonOK
			b.attachGroup(a, g)
		case p.Running():
			a.State, a.StateReason = model.AppRunning, model.ReasonOK
		case p.DaemonRunning:
			a.State, a.StateReason = model.AppStopped, model.ReasonPM2Stopped
		default:
			a.State, a.StateReason = model.AppStopped, model.ReasonPM2NoDaemon
			if !b.in.BootAt.IsZero() && !p.DaemonSeenAt.IsZero() && p.DaemonSeenAt.Before(b.in.BootAt) {
				a.StateDetail = model.Text{
					AR: "لم يعمل pm2 منذ إعادة تشغيل السيرفر، والأرجح أن تشغيله التلقائي (pm2 startup) غير مضبوط",
					EN: "pm2 has not run since the server restarted; its autostart (pm2 startup) is probably not set up",
				}
			}
		}
	}
}

func (b *appBuilder) fromUnits() {
	units := map[string]model.Unit{}
	for _, u := range b.in.Inventory.Units {
		units[u.Name] = u
	}
	for _, g := range b.in.Groups {
		if g.Unit == "" || g.Kind == model.KindKernel || strings.HasPrefix(g.Key, "pm2:") {
			continue
		}
		u := units[g.Unit]
		a := b.add(model.App{ID: "unit:" + g.Unit, Name: strings.TrimSuffix(g.Unit, ".service"), Kind: model.AppKindSystemd, Owner: u.User, Dir: u.WorkingDir, Restarts: u.NRestarts, State: model.AppRunning, StateReason: model.ReasonOK, System: isSystemUnit(g.Unit)})
		b.attachGroup(a, g)
	}
	for _, u := range b.in.Inventory.Units {
		if u.ActiveState != "failed" {
			continue
		}
		if _, ok := b.apps["unit:"+u.Name]; ok {
			continue
		}
		b.add(model.App{ID: "unit:" + u.Name, Name: strings.TrimSuffix(u.Name, ".service"), Kind: model.AppKindSystemd, Owner: u.User, Dir: u.WorkingDir, Restarts: u.NRestarts, State: model.AppFailed, StateReason: model.ReasonUnitFailed, StateDetail: unitFailure(u), System: isSystemUnit(u.Name)})
	}
	timed := map[string]bool{}
	for _, t := range b.in.Inventory.Timers {
		timed[t.Activates] = true
	}
	for _, u := range b.in.Inventory.Units {
		if u.ActiveState != "inactive" || u.Type == "oneshot" || timed[u.Name] || isSystemUnit(u.Name) || !strings.HasPrefix(u.FragmentPath, adminUnitsDir) {
			continue
		}
		if _, ok := b.apps["unit:"+u.Name]; ok {
			continue
		}
		reason, detail := unitStop(u)
		b.add(model.App{ID: "unit:" + u.Name, Name: strings.TrimSuffix(u.Name, ".service"), Kind: model.AppKindSystemd, Owner: u.User, Dir: u.WorkingDir, Restarts: u.NRestarts, State: model.AppStopped, StateReason: reason, StateDetail: detail})
	}
}

func (b *appBuilder) fromProcesses() {
	for _, g := range b.in.Groups {
		if g.Unit != "" || g.Kind == model.KindKernel || strings.HasPrefix(g.Key, "pm2:") {
			continue
		}
		if len(g.Ports) == 0 && g.Mem.AnonBytes < minProcessMemBytes {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(g.Key, "exe:"), "comm:")
		a := b.add(model.App{ID: "proc:" + name, Name: path.Base(name), Kind: model.AppKindProcess, State: model.AppRunning, StateReason: model.ReasonOK})
		b.attachGroup(a, g)
	}
}

func sameTree(a, c string) bool {
	if len(a) < 4 || len(c) < 4 {
		return false
	}
	a, c = strings.TrimSuffix(a, "/"), strings.TrimSuffix(c, "/")
	return a == c || strings.HasPrefix(a, c+"/") || strings.HasPrefix(c, a+"/")
}

func (b *appBuilder) ownerOf(v model.Vhost) (id, by string, missing []uint16) {
	for _, p := range v.UpstreamPorts {
		if owner, ok := b.byPort[p]; ok {
			if b.apps[owner].State == model.AppRunning && b.listening(p) {
				id, by = owner, "port"
			} else if id == "" {
				id, by = owner, "pm2_port"
			}
		}
		if !b.listening(p) {
			missing = append(missing, p)
		}
	}
	if id != "" {
		return id, by, missing
	}
	if v.Root != "" {
		for _, aid := range b.order {
			if a := b.apps[aid]; !a.System && sameTree(a.Dir, v.Root) {
				return aid, "folder", missing
			}
		}
	}
	return "", "", missing
}

func (b *appBuilder) listening(p uint16) bool {
	for _, g := range b.in.Groups {
		for _, gp := range g.Ports {
			if gp == p {
				return true
			}
		}
	}
	return false
}

func (b *appBuilder) linkDomains() {
	for _, v := range b.in.Inventory.Vhosts {
		name := vhostName(v)
		id, by, missing := b.ownerOf(v)
		var a *model.App
		if id != "" {
			a = b.apps[id]
		} else {
			state, reason := model.AppRunning, model.ReasonOK
			if len(missing) > 0 && len(missing) == len(v.UpstreamPorts) {
				state, reason = model.AppBroken, model.ReasonUpstreamDown
			}
			a = b.add(model.App{ID: "site:" + name, Name: name, Kind: model.AppKindSite, Dir: v.Root, State: state, StateReason: reason})
			by = "site"
		}
		if len(missing) < len(v.UpstreamPorts) {
			missing = nil
		}
		d := model.AppDomain{Name: name, File: v.File, UpstreamPorts: v.UpstreamPorts, LinkedBy: by, UpstreamMissing: missing}
		if t, ok := b.in.Traffic[v.AccessLog]; ok {
			d.LastRequestAt, d.Requests24h, d.BotRequests24h, d.Errors5xx24h, d.TopPaths, d.SlowPaths = t.LastRequestAt, t.Requests24h, t.BotRequests24h, t.Errors5xx24h, t.TopPaths, t.SlowPaths
			d.TimedRequests, d.P50Millis, d.P95Millis = t.TimedRequests, t.P50Millis, t.P95Millis
			if !t.LastHumanAt.IsZero() {
				d.LastRequestAt = t.LastHumanAt
			}
			d.HasTraffic = true
		} else if !v.LastRequestAt.IsZero() {
			d.LastRequestAt = v.LastRequestAt
		}
		merged := false
		for i := range a.Domains {
			if a.Domains[i].Name == name {
				for _, p := range d.UpstreamPorts {
					a.Domains[i].UpstreamPorts = appendPort(a.Domains[i].UpstreamPorts, p)
				}
				if d.LastRequestAt.After(a.Domains[i].LastRequestAt) {
					a.Domains[i].LastRequestAt = d.LastRequestAt
				}
				if len(a.Domains[i].UpstreamMissing) == 0 {
					a.Domains[i].UpstreamMissing = d.UpstreamMissing
				}
				merged = true
			}
		}
		if !merged {
			a.Domains = append(a.Domains, d)
		}
	}
}

func (b *appBuilder) finish(a *model.App) {
	now := b.in.Now
	sort.Slice(a.Ports, func(i, j int) bool { return a.Ports[i] < a.Ports[j] })
	if b.in.HostMemTotalBytes > 0 {
		a.MemSharePct = float64(a.Mem.AnonBytes) / float64(b.in.HostMemTotalBytes) * 100
	}
	if len(a.Dir) > 3 {
		for _, c := range b.in.Inventory.Cron {
			if strings.Contains(c.Command, a.Dir) {
				a.Cron = append(a.Cron, c)
			}
		}
	}
	for _, d := range a.Domains {
		if d.LastRequestAt.After(a.LastRequestAt) {
			a.LastRequestAt = d.LastRequestAt
		}
	}
	known, seen := b.in.Known[a.ID]
	a.FirstSeen = now
	if seen {
		a.FirstSeen = known.FirstSeen
		a.LastActiveAt = known.LastActiveAt
		if known.LastRequestAt.After(a.LastRequestAt) {
			a.LastRequestAt = known.LastRequestAt
		}
	}
	if a.State == model.AppRunning && (a.CPUPct >= activeCPUPct || a.AvgCPUPct >= activeCPUPct) {
		a.LastActiveAt = now
	}
	a.LastUsedAt = a.LastRequestAt
	if a.LastActiveAt.After(a.LastUsedAt) {
		a.LastUsedAt = a.LastActiveAt
	}
	switch {
	case seen && known.State == a.State:
		a.StateSince, a.SinceExact = known.StateSince, known.SinceExact
	case seen:
		a.StateSince, a.SinceExact = now, true
	case a.State != model.AppRunning && !a.LastOutputAt.IsZero():
		a.StateSince = a.LastOutputAt
	default:
		a.StateSince = now
	}
	watched := now.Sub(a.FirstSeen) >= b.in.UnusedAfter
	quiet := a.LastUsedAt.IsZero() || now.Sub(a.LastUsedAt) >= b.in.UnusedAfter
	a.Unused = a.State == model.AppRunning && !a.System && watched && quiet
}

func AppRecords(apps []model.App) []model.AppRecord {
	out := make([]model.AppRecord, 0, len(apps))
	for _, a := range apps {
		out = append(out, model.AppRecord{ID: a.ID, FirstSeen: a.FirstSeen, State: a.State, StateSince: a.StateSince, SinceExact: a.SinceExact, LastRequestAt: a.LastRequestAt, LastActiveAt: a.LastActiveAt})
	}
	return out
}

func nameOwners(apps []model.App) {
	seen := map[string]int{}
	for _, a := range apps {
		seen[a.Name]++
	}
	for i := range apps {
		if a := &apps[i]; seen[a.Name] > 1 && a.Owner != "" {
			a.Name += " (" + a.Owner + ")"
		}
	}
}
