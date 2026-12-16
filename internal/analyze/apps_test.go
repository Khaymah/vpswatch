package analyze

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func appsByID(apps []model.App) map[string]model.App {
	m := map[string]model.App{}
	for _, a := range apps {
		m[a.ID] = a
	}
	return m
}

func panelHost(now time.Time) AppsInput {
	return AppsInput{
		Now:               now,
		HostMemTotalBytes: 1000 * mib,
		Groups: []model.Group{
			{Key: "pm2:shop-api", Kind: "bun", Ports: []uint16{7701}, CPUPct: 4, Mem: model.MemBreakdown{AnonBytes: 300 * mib}, Procs: []model.ProcKey{{PID: 10}, {PID: 11}}},
			{Key: "exe:/www/server/nginx/sbin/nginx", Kind: "nginx", Ports: []uint16{80, 443}, Mem: model.MemBreakdown{AnonBytes: 40 * mib}},
			{Key: "mysqld.service", Unit: "mysqld.service", Kind: "mysql", Ports: []uint16{3306}, Mem: model.MemBreakdown{AnonBytes: 200 * mib}},
			{Key: "systemd-journald.service", Unit: "systemd-journald.service", Kind: model.KindUnknown, Mem: model.MemBreakdown{AnonBytes: 20 * mib}},
			{Key: "exe:/usr/bin/tiny", Kind: model.KindUnknown, Mem: model.MemBreakdown{AnonBytes: 1 * mib}},
			{Key: "kernel", Kind: model.KindKernel},
		},
		Inventory: model.Inventory{
			PM2: []model.PM2App{
				{Name: "shop-api", Owner: "www", Cwd: "/www/wwwroot/shop", DaemonRunning: true, PIDs: []int32{10}, Port: 7701},
				{Name: "old-api", Owner: "sab", Cwd: "/www/wwwroot/old", DaemonRunning: true, Port: 4601, LastOutputAt: now.Add(-20 * 24 * time.Hour)},
			},
			Units: []model.Unit{{Name: "mysqld.service", ActiveState: "active"}, {Name: "backup.service", ActiveState: "failed", SubState: "failed"}},
			Vhosts: []model.Vhost{
				{File: "/v/shop.conf", ServerNames: []string{"shop.example.com"}, Listen: []string{"80"}, UpstreamPorts: []uint16{7701}, AccessLog: "/www/wwwlogs/shop.log"},
				{File: "/v/shop.conf", ServerNames: []string{"shop.example.com"}, Listen: []string{"443"}, UpstreamPorts: []uint16{7701}, AccessLog: "/www/wwwlogs/shop.log"},
				{File: "/v/old.conf", ServerNames: []string{"old.example.com"}, UpstreamPorts: []uint16{4601}},
				{File: "/v/ghost.conf", ServerNames: []string{"ghost.example.com"}, UpstreamPorts: []uint16{9999}},
				{File: "/v/static.conf", ServerNames: []string{"docs.example.com"}, Root: "/www/wwwroot/docs"},
			},
			Cron: []model.CronEntry{{Command: "cd /www/wwwroot/shop && bun run job.ts"}, {Command: "/usr/bin/other"}},
		},
		Traffic: map[string]model.Traffic{"/www/wwwlogs/shop.log": {LastRequestAt: now.Add(-time.Minute), LastHumanAt: now.Add(-5 * time.Minute), Requests24h: 900, Errors5xx24h: 3}},
	}
}

func TestApps_LinksDomainsFoldersAndCron(t *testing.T) {
	now := time.Unix(1764600000, 0)
	apps := appsByID(Apps(panelHost(now)))

	shop := apps["pm2:shop-api"]
	if shop.State != model.AppRunning || shop.ProcCount != 2 || shop.MemSharePct != 30 || len(shop.Cron) != 1 {
		t.Errorf("shop %+v", shop)
	}
	if len(shop.Domains) != 1 || shop.Domains[0].LinkedBy != "port" || shop.Domains[0].Requests24h != 900 || !shop.LastRequestAt.Equal(now.Add(-5*time.Minute)) {
		t.Errorf("shop domains %+v last %v", shop.Domains, shop.LastRequestAt)
	}

	old := apps["pm2:old-api"]
	if old.State != model.AppStopped || old.StateReason != model.ReasonPM2Stopped || old.SinceExact || !old.StateSince.Equal(now.Add(-20*24*time.Hour)) {
		t.Errorf("old %+v", old)
	}
	if len(old.Domains) != 1 || old.Domains[0].LinkedBy != "pm2_port" || len(old.Domains[0].UpstreamMissing) != 1 {
		t.Errorf("old domains %+v", old.Domains)
	}

	ghost := apps["site:ghost.example.com"]
	if ghost.State != model.AppBroken || ghost.StateReason != model.ReasonUpstreamDown {
		t.Errorf("ghost %+v", ghost)
	}
	if docs := apps["site:docs.example.com"]; docs.State != model.AppRunning || docs.Kind != model.AppKindSite {
		t.Errorf("docs %+v", docs)
	}
	if apps["unit:backup.service"].State != model.AppFailed {
		t.Errorf("backup %+v", apps["unit:backup.service"])
	}
	if !apps["unit:systemd-journald.service"].System || apps["unit:mysqld.service"].System {
		t.Error("system flag")
	}
	if _, ok := apps["proc:/usr/bin/tiny"]; ok {
		t.Error("tiny process listed as an app")
	}
	if a, ok := apps["proc:/www/server/nginx/sbin/nginx"]; !ok || a.Name != "nginx" {
		t.Errorf("panel nginx %+v", a)
	}
}

func TestApps_StateSinceAndUnusedFromRegistry(t *testing.T) {
	now := time.Unix(1764600000, 0)
	in := panelHost(now)
	in.Traffic = nil
	in.Groups[0].CPUPct = 0
	in.Known = map[string]model.AppRecord{
		"pm2:shop-api": {ID: "pm2:shop-api", FirstSeen: now.Add(-30 * 24 * time.Hour), State: model.AppRunning, StateSince: now.Add(-30 * 24 * time.Hour), SinceExact: true, LastActiveAt: now.Add(-16 * 24 * time.Hour)},
		"pm2:old-api":  {ID: "pm2:old-api", FirstSeen: now.Add(-3 * 24 * time.Hour), State: model.AppRunning, StateSince: now.Add(-3 * 24 * time.Hour), SinceExact: true},
	}
	apps := appsByID(Apps(in))
	if shop := apps["pm2:shop-api"]; !shop.Unused || !shop.StateSince.Equal(now.Add(-30*24*time.Hour)) {
		t.Errorf("shop should be unused after 16 quiet days: %+v", shop)
	}
	if old := apps["pm2:old-api"]; !old.StateSince.Equal(now) || !old.SinceExact {
		t.Errorf("old just changed state, since should be now and exact: %+v", old)
	}
	if mysql := apps["unit:mysqld.service"]; mysql.Unused {
		t.Error("an app first seen now cannot be called unused")
	}
	recs := AppRecords(Apps(in))
	if len(recs) == 0 || recs[0].ID == "" {
		t.Error("records")
	}
}

func TestApps_StoppedUnitsSayWhy(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	boot := now.Add(-2 * time.Hour)
	admin := "/etc/systemd/system/"
	in := AppsInput{Now: now, BootAt: boot, Inventory: model.Inventory{
		Units: []model.Unit{
			{Name: "queue.service", ActiveState: "inactive", UnitFileState: "enabled", FragmentPath: admin + "queue.service"},
			{Name: "legacy.service", ActiveState: "inactive", UnitFileState: "disabled", FragmentPath: admin + "legacy.service"},
			{Name: "worker.service", ActiveState: "inactive", UnitFileState: "enabled", FragmentPath: admin + "worker.service", StartedAt: now.Add(-time.Hour)},
			{Name: "job.service", ActiveState: "inactive", UnitFileState: "enabled", FragmentPath: admin + "job.service", Type: "oneshot"},
			{Name: "report.service", ActiveState: "inactive", UnitFileState: "enabled", FragmentPath: admin + "report.service"},
			{Name: "distro.service", ActiveState: "inactive", UnitFileState: "enabled", FragmentPath: "/lib/systemd/system/distro.service"},
			{Name: "cron.service", ActiveState: "inactive", UnitFileState: "enabled", FragmentPath: admin + "cron.service"},
		},
		Timers: []model.Timer{{Name: "report.timer", Activates: "report.service"}},
		PM2: []model.PM2App{
			{Name: "api", Owner: "www", DaemonSeenAt: boot.Add(-24 * time.Hour)},
			{Name: "site", Owner: "sab", DaemonSeenAt: boot.Add(time.Minute)},
		},
	}}
	apps := appsByID(Apps(in))
	for id, want := range map[string]string{"unit:queue.service": model.ReasonUnitNotStart, "unit:legacy.service": model.ReasonUnitDisabled, "unit:worker.service": model.ReasonUnitStopped} {
		a, ok := apps[id]
		if !ok || a.State != model.AppStopped || a.StateReason != want || a.StateDetail.AR == "" || a.StateDetail.EN == "" {
			t.Errorf("%s: %+v", id, a)
		}
	}
	for _, id := range []string{"unit:job.service", "unit:report.service", "unit:distro.service", "unit:cron.service"} {
		if _, ok := apps[id]; ok {
			t.Errorf("%s should not be listed as a stopped app", id)
		}
	}
	if d := apps["pm2:api"].StateDetail; apps["pm2:api"].StateReason != model.ReasonPM2NoDaemon || d.AR == "" {
		t.Errorf("pm2 that did not come back after the boot: %+v", apps["pm2:api"])
	}
	if d := apps["pm2:site"].StateDetail; d.AR != "" {
		t.Errorf("pm2 seen after the boot must not blame the restart: %+v", d)
	}
	list := make([]model.App, 0, len(apps))
	for _, a := range apps {
		list = append(list, a)
	}
	var found *model.Insight
	for _, i := range Insights(InsightsInput{Now: now, Apps: list}) {
		if i.Kind == InsightStoppedUnit {
			found = &i
		}
	}
	if found == nil || len(found.Items) != 2 || found.Severity != model.SeverityInfo {
		t.Fatalf("stopped units insight: %+v", found)
	}
	for _, it := range found.Items {
		if it.Subject == "legacy" {
			t.Error("a unit disabled on purpose raised an insight")
		}
	}
}

func TestApps_NamesFromRealServerReport(t *testing.T) {
	now := time.Unix(1764600000, 0)
	in := AppsInput{Now: now, HostMemTotalBytes: 1000 * mib,
		Groups: []model.Group{{Key: "init.scope", Unit: "init.scope", Kind: model.KindUnknown, CPUPct: 3.9}},
		Inventory: model.Inventory{
			PM2: []model.PM2App{{Name: "NovaServer", Owner: "root", NameShared: true}, {Name: "NovaServer", Owner: "sab", NameShared: true}, {Name: "ExistaServer", Owner: "sab"}},
			Vhosts: []model.Vhost{
				{File: "/www/server/panel/vhost/nginx/0.default.conf", ServerNames: []string{"_"}, Listen: []string{"80"}},
				{File: "/www/server/panel/vhost/nginx/phpfpm_status.conf", Listen: []string{"127.0.0.1:999"}},
			},
		}}
	names := map[string]model.App{}
	for _, a := range Apps(in) {
		names[a.Name] = a
	}
	for _, want := range []string{"NovaServer (root)", "NovaServer (sab)", "ExistaServer", "0.default", "phpfpm_status"} {
		if _, ok := names[want]; !ok {
			t.Errorf("missing app %q in %v", want, keys(names))
		}
	}
	if a := names["init.scope"]; !a.System {
		t.Errorf("init.scope must be a system app: %+v", a)
	}
}

func keys(m map[string]model.App) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
