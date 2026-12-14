package classify

import (
	"slices"
	"strings"
	"testing"

	"github.com/Khaymah/vpswatch/internal/model"
)

func proc(pid int32, comm, exe, cgroup string, cmd ...string) model.Proc {
	return model.Proc{Key: model.ProcKey{PID: pid, StartTime: uint64(pid) * 10}, Comm: comm, Exe: exe, CgroupPath: cgroup, Cmdline: cmd}
}

func sampleSnapshot() model.Snapshot {
	nginxMaster := proc(100, "nginx", "/usr/sbin/nginx", "/system.slice/nginx.service", "nginx: master process")
	nginxMaster.ListenPorts = []uint16{443, 80}
	nginxMaster.CPUPct, nginxMaster.PSSBytes = 0.5, 1000
	nginxWorker := proc(101, "nginx", "/usr/sbin/nginx", "/system.slice/nginx.service", "nginx: worker process")
	nginxWorker.CPUPct, nginxWorker.PSSBytes = 0.7, 3000
	god := proc(300, "PM2 v5.3.0: God", "/usr/bin/node", "/system.slice/pm2-root.service", "PM2 v5.3.0: God Daemon (/root/.pm2)")
	shop := proc(301, "node", "/usr/bin/node", "/system.slice/pm2-root.service", "node", "/var/www/shop/server.js")
	pg := proc(400, "postgres", "/usr/lib/postgresql/16/bin/postgres", "/system.slice/system-postgresql.slice/postgresql@16-main.service", "postgres", "-D", "/var/lib/postgresql/16/main")
	vscode := proc(500, "node", "/home/sabry/.vscode-server/bin/abc/node", "/user.slice/user-1000.slice/session-3.scope", "node", "server-main.js")
	bash := proc(501, "bash", "/usr/bin/bash", "/user.slice/user-1000.slice/session-3.scope", "-bash")
	kworker := model.Proc{Key: model.ProcKey{PID: 7, StartTime: 1}, Comm: "kworker/0:1", IsKernelThread: true}
	initProc := proc(1, "systemd", "/usr/lib/systemd/systemd", "/init.scope", "/sbin/init")
	stray := proc(600, "mystery", "", "/", "mystery")
	journald := proc(200, "systemd-journal", "/usr/lib/systemd/systemd-journald", "/system.slice/systemd-journald.service")
	cronJob := proc(700, "sh", "/usr/bin/dash", "/system.slice/cron.service", "/bin/sh", "-c", "/root/backup.sh")
	return model.Snapshot{
		Procs: []model.Proc{nginxMaster, nginxWorker, god, shop, pg, vscode, bash, kworker, initProc, stray, journald, cronJob},
		Cgroups: []model.Cgroup{
			{Path: "/system.slice/nginx.service", CPUPct: 2.5, Mem: model.MemBreakdown{AnonBytes: 4096, FileBytes: 8192}},
			{Path: "/system.slice/cron.service/sub-a", CPUPct: 30, Mem: model.MemBreakdown{AnonBytes: 100}},
			{Path: "/system.slice/cron.service/sub-b", CPUPct: 10, Mem: model.MemBreakdown{AnonBytes: 50}},
		},
	}
}

func groupsByKey(t *testing.T) map[string]model.Group {
	t.Helper()
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]model.Group{}
	for _, g := range c.Groups(sampleSnapshot()) {
		out[g.Key] = g
	}
	return out
}

func TestGroupKinds(t *testing.T) {
	groups := groupsByKey(t)
	tests := []struct {
		key  string
		kind model.Kind
		unit string
	}{
		{"nginx.service", "nginx", "nginx.service"},
		{"pm2-root.service", "pm2", "pm2-root.service"},
		{"postgresql@16-main.service", "postgres", "postgresql@16-main.service"},
		{"systemd-journald.service", "system", "systemd-journald.service"},
		{"cron.service", model.KindCronJob, "cron.service"},
		{"exe:/home/sabry/.vscode-server/bin/abc/node", "node-app", ""},
		{"exe:/usr/bin/bash", model.KindUserSession, ""},
		{"exe:/usr/lib/systemd/systemd", "system", ""},
		{"comm:mystery", model.KindUnknown, ""},
		{"kernel", model.KindKernel, ""},
	}
	if len(groups) != len(tests) {
		keys := make([]string, 0, len(groups))
		for k := range groups {
			keys = append(keys, k)
		}
		t.Fatalf("got %d groups: %v", len(groups), keys)
	}
	for _, tt := range tests {
		g, ok := groups[tt.key]
		if !ok {
			t.Errorf("missing group %s", tt.key)
			continue
		}
		if g.Kind != tt.kind || g.Unit != tt.unit {
			t.Errorf("%s: kind %q unit %q, want %q %q", tt.key, g.Kind, g.Unit, tt.kind, tt.unit)
		}
	}
}

func TestGroupConfidence(t *testing.T) {
	groups := groupsByKey(t)
	if c := groups["nginx.service"].KindConfidence; c != 1 {
		t.Errorf("nginx matched unit, exe, comm and ports: confidence %v", c)
	}
	if c := groups["comm:mystery"].KindConfidence; c != 0 {
		t.Errorf("unknown confidence %v", c)
	}
	if c := groups["kernel"].KindConfidence; c != 1 {
		t.Errorf("kernel confidence %v", c)
	}
}

func TestGroupAggregates(t *testing.T) {
	groups := groupsByKey(t)
	ng := groups["nginx.service"]
	if ng.CPUPct != 2.5 || ng.Mem.AnonBytes != 4096 || ng.Mem.PSSBytes != 4000 || ng.CgroupPath != "/system.slice/nginx.service" {
		t.Fatalf("nginx must take cgroup cpu/mem and proc pss: %+v", ng)
	}
	if !slices.Equal(ng.Ports, []uint16{80, 443}) || len(ng.Procs) != 2 {
		t.Fatalf("nginx ports %v procs %v", ng.Ports, ng.Procs)
	}
	cron := groups["cron.service"]
	if cron.CPUPct != 40 || cron.Mem.AnonBytes != 150 {
		t.Fatalf("cron must sum child cgroups: %+v", cron)
	}
	pm2 := groups["pm2-root.service"]
	if len(pm2.Procs) != 2 || pm2.CPUPct != 0 {
		t.Fatalf("pm2 without cgroup stats sums procs: %+v", pm2)
	}
	if groups["kernel"].CgroupPath != "" || groups["exe:/usr/bin/bash"].CgroupPath != "" {
		t.Fatal("only unit groups carry a cgroup path")
	}
}

func TestGroupsSortedAndStable(t *testing.T) {
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	a := c.Groups(sampleSnapshot())
	b := c.Groups(sampleSnapshot())
	if !slices.IsSortedFunc(a, func(x, y model.Group) int { return strings.Compare(x.Key, y.Key) }) {
		t.Fatal("groups not sorted by key")
	}
	if len(a) != len(b) {
		t.Fatal("cached run differs")
	}
	for i := range a {
		if a[i].Key != b[i].Key || a[i].Kind != b[i].Kind {
			t.Fatalf("cached run differs at %d: %+v vs %+v", i, a[i], b[i])
		}
	}
}

func TestHitsCacheEvicted(t *testing.T) {
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	c.Groups(sampleSnapshot())
	if len(c.hits) == 0 {
		t.Fatal("cache not filled")
	}
	c.Groups(model.Snapshot{Procs: []model.Proc{proc(9, "x", "/x", "/")}})
	if len(c.hits) != 1 {
		t.Fatalf("cache kept %d entries", len(c.hits))
	}
}

func TestUnitOf(t *testing.T) {
	tests := []struct{ in, unit, path, manager string }{
		{"/system.slice/nginx.service", "nginx.service", "/system.slice/nginx.service", ""},
		{"/system.slice/docker.service/sub", "docker.service", "/system.slice/docker.service", ""},
		{"/user.slice/user-1000.slice/user@1000.service/app.slice/app.service", "app.service", "/user.slice/user-1000.slice/user@1000.service/app.slice/app.service", "user@1000.service"},
		{"/user.slice/user-1000.slice/user@1000.service/init.scope", "user@1000.service", "/user.slice/user-1000.slice/user@1000.service", ""},
		{"/system.slice/docker-0123abcd.scope", "docker-0123abcd.scope", "/system.slice/docker-0123abcd.scope", ""},
		{"/user.slice/user-1000.slice/session-3.scope", "", "", ""},
		{"/", "", "", ""},
		{"", "", "", ""},
	}
	for _, tt := range tests {
		if u, p, m := unitOf(tt.in); u != tt.unit || p != tt.path || m != tt.manager {
			t.Errorf("unitOf(%q) = %q %q %q, want %q %q %q", tt.in, u, p, m, tt.unit, tt.path, tt.manager)
		}
	}
}

func classifyOne(t *testing.T, procs ...model.Proc) map[string]model.Group {
	t.Helper()
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]model.Group{}
	for _, g := range c.Groups(model.Snapshot{Procs: procs}) {
		out[g.Key] = g
	}
	return out
}

func TestSameUnitInDifferentManagersStaysApart(t *testing.T) {
	groups := classifyOne(t,
		proc(10, "dbus-daemon", "/usr/bin/dbus-daemon", "/system.slice/dbus.service"),
		proc(11, "dbus-daemon", "/usr/bin/dbus-daemon", "/user.slice/user-1000.slice/user@1000.service/session.slice/dbus.service"),
		proc(12, "dbus-daemon", "/usr/bin/dbus-daemon", "/user.slice/user-1001.slice/user@1001.service/session.slice/dbus.service"),
	)
	for _, k := range []string{"dbus.service", "user@1000.service/dbus.service", "user@1001.service/dbus.service"} {
		if g, ok := groups[k]; !ok || len(g.Procs) != 1 {
			t.Errorf("group %s: %+v", k, g)
		}
	}
}

func TestNestedCgroupsNotDoubleCounted(t *testing.T) {
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	gs := c.Groups(model.Snapshot{
		Procs: []model.Proc{proc(20, "containerd-shim", "/usr/bin/containerd-shim", "/system.slice/app.service/a/b")},
		Cgroups: []model.Cgroup{
			{Path: "/system.slice/app.service/a", CPUPct: 50, Mem: model.MemBreakdown{AnonBytes: 900}},
			{Path: "/system.slice/app.service/a/b", CPUPct: 40, Mem: model.MemBreakdown{AnonBytes: 600}},
			{Path: "/system.slice/app.service/c", CPUPct: 5, Mem: model.MemBreakdown{AnonBytes: 100}},
		},
	})
	if len(gs) != 1 || gs[0].CPUPct != 55 || gs[0].Mem.AnonBytes != 1000 {
		t.Fatalf("got %+v", gs)
	}
}

func TestDeletedExeStillMatches(t *testing.T) {
	groups := classifyOne(t, proc(30, "nginx", "/usr/sbin/nginx (deleted)", "/"))
	if g, ok := groups["exe:/usr/sbin/nginx"]; !ok || g.Kind != "nginx" {
		t.Fatalf("got %+v", groups)
	}
}

func TestTitleChangeReclassifies(t *testing.T) {
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	p := proc(40, "bash", "/usr/bin/bash", "/")
	if g := c.Groups(model.Snapshot{Procs: []model.Proc{p}})[0]; g.Kind != model.KindUnknown {
		t.Fatalf("before exec: %s", g.Kind)
	}
	p.Comm, p.Exe = "redis-server", "/usr/bin/redis-server"
	if g := c.Groups(model.Snapshot{Procs: []model.Proc{p}})[0]; g.Kind != "redis" {
		t.Fatalf("after exec: %s", g.Kind)
	}
	if len(c.hits) != 1 {
		t.Fatalf("stale cache entries: %d", len(c.hits))
	}
}

func TestScoringEdges(t *testing.T) {
	portOnly := proc(50, "mystery", "/opt/mystery", "/")
	portOnly.ListenPorts = []uint16{5432}
	tests := []struct {
		name string
		p    model.Proc
		key  string
		kind model.Kind
	}{
		{"port alone is below the minimum", portOnly, "exe:/opt/mystery", model.KindUnknown},
		{"python script in a system unit stays system", proc(51, "unattended-upgr", "/usr/bin/python3", "/system.slice/unattended-upgrades.service", "/usr/bin/python3", "/usr/bin/unattended-upgrade"), "unattended-upgrades.service", "system"},
		{"python glob does not cross into other names", proc(52, "node", "/opt/pythonx/bin/node", "/"), "exe:/opt/pythonx/bin/node", "node-app"},
		{"container scope", proc(53, "app", "/app/server", "/system.slice/docker-abc.scope"), "docker-abc.scope", "container"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, ok := classifyOne(t, tt.p)[tt.key]
			if !ok || g.Kind != tt.kind {
				t.Fatalf("got %+v", g)
			}
		})
	}
}
