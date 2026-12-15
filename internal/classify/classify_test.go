package classify

import (
	"slices"
	"testing"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestParseSignatures_RejectsEmptyKind(t *testing.T) {
	if _, err := ParseSignatures([]byte("signatures:\n  - comm: [x]\n")); err == nil {
		t.Error("expected error")
	}
}

func TestParseSignatures_RejectsNoPatterns(t *testing.T) {
	if _, err := ParseSignatures([]byte("signatures:\n  - kind: x\n")); err == nil {
		t.Error("expected error")
	}
}

func TestDefaultSignatures_Load(t *testing.T) {
	if len(DefaultSignatures()) < 10 {
		t.Error("default signatures too few")
	}
}

func TestMatcher_Match_Table(t *testing.T) {
	m := NewMatcher(DefaultSignatures())
	cases := []struct {
		name string
		s    Subject
		want model.Kind
		min  float32
	}{
		{"nginx under unit", Subject{Unit: "nginx.service", Exe: "/usr/sbin/nginx", Comm: "nginx"}, "nginx", 1},
		{"nginx without systemd", Subject{Exe: "/usr/sbin/nginx", Comm: "nginx"}, "nginx", 0.6},
		{"postgres child", Subject{Unit: "postgresql@16-main.service", Exe: "/usr/lib/postgresql/16/bin/postgres", Comm: "postgres"}, "postgresql", 0.6},
		{"node app in custom unit", Subject{Unit: "api.service", Exe: "/usr/bin/node", Comm: "node"}, "node", 1},
		{"unknown binary", Subject{Unit: "foo.service", Exe: "/opt/foo/foo", Comm: "foo"}, model.KindUnknown, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			k, conf := m.Match(c.s)
			if k != c.want || conf < c.min {
				t.Errorf("got %s %.2f", k, conf)
			}
		})
	}
}

func TestKeyFor_Table(t *testing.T) {
	cases := []struct {
		p       model.Proc
		key     string
		hasUnit bool
	}{
		{model.Proc{IsKernelThread: true}, KernelGroupKey, false},
		{model.Proc{CgroupPath: "/system.slice/nginx.service", Exe: "/usr/sbin/nginx"}, "nginx.service", true},
		{model.Proc{CgroupPath: "/user.slice/user-1000.slice/session-3.scope", Exe: "/usr/bin/dash"}, "exe:/usr/bin/dash", false},
		{model.Proc{CgroupPath: "/system.slice/docker-ab.scope/init"}, "docker-ab.scope", true},
		{model.Proc{CgroupPath: "/", Exe: "/usr/bin/app"}, "exe:/usr/bin/app", false},
		{model.Proc{Comm: "zombie"}, "comm:zombie", false},
		{model.Proc{CgroupPath: "/user.slice/user-1000.slice/user@1000.service/session.slice/dbus.service"}, "user@1000.service/dbus.service", true},
		{model.Proc{CgroupPath: "/user.slice/user-1000.slice/user@1000.service/init.scope"}, "user@1000.service/init.scope", true},
		{model.Proc{CgroupPath: "/system.slice/dbus.service"}, "dbus.service", true},
		{model.Proc{CgroupPath: "/", Exe: "/usr/sbin/nginx (deleted)"}, "exe:/usr/sbin/nginx", false},
	}
	for _, c := range cases {
		key, unit, _ := KeyFor(c.p)
		if key != c.key || (unit != "") != c.hasUnit {
			t.Errorf("%+v: got %q unit=%q", c.p, key, unit)
		}
	}
}

func TestGrouper_Group_UsesCgroupAccounting(t *testing.T) {
	procs := []model.Proc{
		{Key: model.ProcKey{PID: 812}, Comm: "nginx", Exe: "/usr/sbin/nginx", CgroupPath: "/system.slice/nginx.service", CPUPct: 1, RSSBytes: 100, PSSBytes: 50, Ports: []uint16{443, 80}},
		{Key: model.ProcKey{PID: 813}, Comm: "nginx", Exe: "/usr/sbin/nginx", CgroupPath: "/system.slice/nginx.service", CPUPct: 2, RSSBytes: 200, PSSBytes: 70, Ports: []uint16{80}},
		{Key: model.ProcKey{PID: 900}, Comm: "app", Exe: "/opt/app", CgroupPath: "/", CPUPct: 30, RSSBytes: 1000},
		{Key: model.ProcKey{PID: 2}, Comm: "kthreadd", IsKernelThread: true, CPUPct: 0.5},
	}
	cgroups := []model.Cgroup{{Path: "/system.slice/nginx.service", CPUPct: 7, Mem: model.MemBreakdown{AnonBytes: 4096, FileBytes: 8192}}}
	groups := New(DefaultSignatures()).Group(procs, cgroups)
	if len(groups) != 3 {
		t.Fatalf("got %d groups", len(groups))
	}
	if groups[0].Key != "exe:/opt/app" || groups[0].CPUPct != 30 || groups[0].Mem.AnonBytes != 1000 {
		t.Errorf("exe group %+v", groups[0])
	}
	ng := groups[1]
	if ng.Key != "nginx.service" || ng.CPUPct != 7 || ng.Mem.AnonBytes != 4096 || ng.Mem.PSSBytes != 120 || ng.Kind != "nginx" || len(ng.Procs) != 2 {
		t.Errorf("nginx group %+v", ng)
	}
	if len(ng.Ports) != 2 || ng.Ports[0] != 80 || ng.Ports[1] != 443 {
		t.Errorf("ports %v", ng.Ports)
	}
	if groups[2].Kind != model.KindKernel {
		t.Errorf("kernel group %+v", groups[2])
	}
}

func TestGrouper_Group_SessionScopeKind(t *testing.T) {
	procs := []model.Proc{
		{Key: model.ProcKey{PID: 10}, Comm: "bash", Exe: "/usr/bin/bash", CgroupPath: "/user.slice/user-0.slice/session-1.scope", CPUPct: 1},
		{Key: model.ProcKey{PID: 11}, Comm: "sh", Exe: "/usr/bin/dash", CgroupPath: "/user.slice/user-0.slice/session-1.scope", CPUPct: 90},
	}
	cgroups := []model.Cgroup{{Path: "/user.slice/user-0.slice/session-1.scope", CPUPct: 95}}
	g := New(DefaultSignatures()).Group(procs, cgroups)
	if len(g) != 2 {
		t.Fatalf("session not split by executable: %+v", g)
	}
	for _, x := range g {
		if x.Kind != model.KindUserSession {
			t.Errorf("%s kind %s", x.Key, x.Kind)
		}
		if x.Key == "exe:/usr/bin/dash" && x.CPUPct != 90 {
			t.Errorf("dash cpu %v", x.CPUPct)
		}
	}
}

func TestGrouper_Group_PM2AliasesSplitApps(t *testing.T) {
	procs := []model.Proc{
		{Key: model.ProcKey{PID: 100}, Comm: "node", Exe: "/usr/bin/node", CgroupPath: "/system.slice/pm2-sab.service", CPUPct: 1, Cmdline: []string{"PM2 v6.0.13: God Daemon (/home/sab/.pm2)"}},
		{Key: model.ProcKey{PID: 200}, PPID: 100, Comm: "node", Exe: "/usr/bin/node", CgroupPath: "/system.slice/pm2-sab.service", CPUPct: 5, RSSBytes: 50},
		{Key: model.ProcKey{PID: 201}, PPID: 200, Comm: "sh", Exe: "/usr/bin/dash", CgroupPath: "/system.slice/pm2-sab.service", CPUPct: 2, RSSBytes: 5},
		{Key: model.ProcKey{PID: 300}, PPID: 100, Comm: "node", Exe: "/usr/bin/node", CgroupPath: "/system.slice/pm2-sab.service", CPUPct: 7},
	}
	gr := New(DefaultSignatures())
	gr.SetAliases(map[int32]string{200: "pm2:api", 300: "pm2:web"})
	got := map[string]model.Group{}
	for _, g := range gr.Group(procs, []model.Cgroup{{Path: "/system.slice/pm2-sab.service", CPUPct: 15}}) {
		got[g.Key] = g
	}
	if g := got["pm2:api"]; len(g.Procs) != 2 || g.CPUPct != 7 || g.Mem.AnonBytes != 55 {
		t.Errorf("api %+v", g)
	}
	if g := got["pm2:web"]; g.CPUPct != 7 {
		t.Errorf("web %+v", g)
	}
	if g := got["pm2-sab.service"]; len(g.Procs) != 1 || g.CPUPct != 1 || g.Unit != "pm2-sab.service" {
		t.Errorf("daemon group %+v", g)
	}
}

func TestGrouper_Group_UserUnitsDoNotCollide(t *testing.T) {
	procs := []model.Proc{
		{Key: model.ProcKey{PID: 10}, Comm: "dbus-daemon", CgroupPath: "/system.slice/dbus.service"},
		{Key: model.ProcKey{PID: 11}, Comm: "dbus-daemon", CgroupPath: "/user.slice/user-1000.slice/user@1000.service/session.slice/dbus.service"},
		{Key: model.ProcKey{PID: 12}, Comm: "dbus-daemon", CgroupPath: "/user.slice/user-1001.slice/user@1001.service/session.slice/dbus.service"},
	}
	groups := New(DefaultSignatures()).Group(procs, nil)
	if len(groups) != 3 {
		t.Fatalf("want 3 groups, got %d", len(groups))
	}
}

func TestGrouper_Group_UnitStatsFromUnitPath(t *testing.T) {
	procs := []model.Proc{
		{Key: model.ProcKey{PID: 20}, Comm: "worker", Exe: "/opt/w", CgroupPath: "/system.slice/app.service/a/b", CPUPct: 1},
		{Key: model.ProcKey{PID: 21}, Comm: "worker", Exe: "/opt/w", CgroupPath: "/system.slice/app.service/c", CPUPct: 1},
	}
	cgroups := []model.Cgroup{
		{Path: "/system.slice/app.service/a", CPUPct: 50, Mem: model.MemBreakdown{AnonBytes: 900}},
		{Path: "/system.slice/app.service/a/b", CPUPct: 40, Mem: model.MemBreakdown{AnonBytes: 600}},
		{Path: "/system.slice/app.service/c", CPUPct: 5, Mem: model.MemBreakdown{AnonBytes: 100}},
	}
	groups := New(DefaultSignatures()).Group(procs, cgroups)
	if len(groups) != 1 || groups[0].CPUPct != 55 || groups[0].Mem.AnonBytes != 1000 || groups[0].CgroupPath != "/system.slice/app.service" {
		t.Fatalf("got %+v", groups)
	}
	exact := append(slices.Clone(cgroups), model.Cgroup{Path: "/system.slice/app.service", CPUPct: 60})
	if g := New(DefaultSignatures()).Group(procs, exact); g[0].CPUPct != 60 {
		t.Fatalf("exact unit cgroup must win: %v", g[0].CPUPct)
	}
}

func TestMatcher_DeletedExeMatches(t *testing.T) {
	procs := []model.Proc{{Key: model.ProcKey{PID: 30}, Comm: "nginx", Exe: "/usr/sbin/nginx (deleted)", CgroupPath: "/"}}
	g := New(DefaultSignatures()).Group(procs, nil)
	if g[0].Kind != "nginx" || g[0].Key != "exe:/usr/sbin/nginx" {
		t.Fatalf("got %+v", g[0])
	}
}
