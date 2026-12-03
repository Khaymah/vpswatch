package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

var fixture = DirFS("testdata/root")

type fakeRunner map[string]string

func (f fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	for prefix, out := range f {
		if strings.HasPrefix(key, prefix) {
			return []byte(out), nil
		}
	}
	return nil, errors.New("unexpected " + key)
}

func TestVhosts_ResolvesUpstreamPortsAndLastRequest(t *testing.T) {
	vs := Vhosts(fixture, nil)
	if len(vs) != 2 {
		t.Fatalf("got %d vhosts: %+v", len(vs), vs)
	}
	app := vs[0]
	if app.File != "/etc/nginx/sites-enabled/app" {
		app = vs[1]
	}
	if !reflect.DeepEqual(app.UpstreamPorts, []uint16{3000, 3001, 4000}) {
		t.Errorf("ports %v", app.UpstreamPorts)
	}
	if app.Root != "/var/www/app/public" || len(app.ServerNames) != 2 || app.Listen[0] != "443" || app.LastRequestAt.IsZero() {
		t.Errorf("app %+v", app)
	}
}

func TestCron_ParsesAllSourcesAndRedacts(t *testing.T) {
	entries := Cron(fixture, func(s string) string { return strings.ReplaceAll(s, "hunter2", "***") })
	if len(entries) != 3 {
		t.Fatalf("got %+v", entries)
	}
	byUser := map[string]string{}
	for _, e := range entries {
		byUser[e.User+" "+e.Schedule] = e.Command
	}
	if byUser["root 17 * * * *"] == "" || byUser["deploy */5 * * * *"] != "/home/deploy/sync.sh" || !strings.Contains(byUser["root @daily"], "--password=***") {
		t.Errorf("got %v", byUser)
	}
}

func TestPM2_ReadsUserDumps(t *testing.T) {
	apps := PM2(fixture)
	if len(apps) != 1 || apps[0].Owner != "deploy" || apps[0].Instances != 2 || apps[0].Cwd != "/srv/api" {
		t.Fatalf("got %+v", apps)
	}
	if !apps[0].DaemonRunning || !reflect.DeepEqual(apps[0].PIDs, []int32{4242}) {
		t.Errorf("daemon %v pids %v (pid 4243 is gone)", apps[0].DaemonRunning, apps[0].PIDs)
	}
	if apps[0].Port != 3000 || apps[0].Restarts != 3 || apps[0].LastOutputAt.IsZero() {
		t.Errorf("port %d restarts %d last output %v", apps[0].Port, apps[0].Restarts, apps[0].LastOutputAt)
	}
	if b, _ := json.Marshal(apps); strings.Contains(string(b), "must-not-leave-the-agent") {
		t.Error("env value leaked from the pm2 dump")
	}
	if al := PM2Aliases(apps); al[4242] != "pm2:"+apps[0].Name || len(al) != 1 {
		t.Errorf("aliases %v", al)
	}
}

func TestUnitsAndTimers_FromSystemctl(t *testing.T) {
	r := fakeRunner{
		"systemctl list-units --type=service":               "nginx.service loaded active running nginx\nold.service loaded failed failed Old\n",
		"systemctl list-units --type=timer":                 "backup.timer loaded active waiting Backup\n",
		"systemctl show --timestamp=unix -p Id,Description": "Id=nginx.service\nActiveState=active\nSubState=running\nNRestarts=0\nMainPID=812\nMemoryMax=infinity\nActiveEnterTimestamp=@1764500000\n\nId=old.service\nActiveState=failed\nSubState=failed\nNRestarts=7\nMemoryMax=536870912\nResult=exit-code\nExecMainStatus=203\n",
		"systemctl show --timestamp=unix -p Id,Unit":        "Id=backup.timer\nUnit=backup.service\nActiveState=active\nNextElapseUSecRealtime=@1764600000\nLastTriggerUSec=n/a\n",
	}
	units, err := Units(context.Background(), r)
	if err != nil || len(units) != 2 {
		t.Fatalf("units %+v %v", units, err)
	}
	if units[0].MainPID != 812 || units[0].MemoryMaxBytes != 0 || !units[0].StartedAt.Equal(time.Unix(1764500000, 0)) {
		t.Errorf("nginx %+v", units[0])
	}
	if units[1].NRestarts != 7 || units[1].MemoryMaxBytes != 512<<20 || units[1].Result != "exit-code" || units[1].ExitStatus != 203 {
		t.Errorf("old %+v", units[1])
	}
	timers, err := Timers(context.Background(), r)
	if err != nil || len(timers) != 1 || timers[0].Activates != "backup.service" || !timers[0].LastRunAt.IsZero() {
		t.Errorf("timers %+v %v", timers, err)
	}
}

func TestUnits_AddsInstalledAdminUnitsThatNeverStarted(t *testing.T) {
	r := fakeRunner{
		"systemctl list-units --type=service":      "nginx.service loaded active running nginx\n",
		"systemctl list-unit-files --type=service": "nginx.service enabled enabled\nqueue.service enabled enabled\nlegacy.service disabled enabled\nfoo@.service enabled enabled\ndistro.service disabled enabled\nstatic.service static -\n",
		"systemctl show --timestamp=unix -p Id,Description": "Id=nginx.service\nActiveState=active\nFragmentPath=/lib/systemd/system/nginx.service\n\n" +
			"Id=queue.service\nActiveState=inactive\nUnitFileState=enabled\nFragmentPath=/etc/systemd/system/queue.service\nType=simple\nActiveEnterTimestamp=0\nInactiveEnterTimestamp=0\n\n" +
			"Id=legacy.service\nActiveState=inactive\nUnitFileState=disabled\nFragmentPath=/etc/systemd/system/legacy.service\nType=simple\nInactiveEnterTimestamp=@1764500000\n\n" +
			"Id=distro.service\nActiveState=inactive\nUnitFileState=disabled\nFragmentPath=/lib/systemd/system/distro.service\n",
	}
	units, err := Units(context.Background(), r)
	if err != nil || len(units) != 3 {
		t.Fatalf("units %+v %v", units, err)
	}
	if units[1].Name != "queue.service" || units[1].Type != "simple" || !units[1].StartedAt.IsZero() || units[1].UnitFileState != "enabled" {
		t.Errorf("queue %+v", units[1])
	}
	if units[2].Name != "legacy.service" || !units[2].StoppedAt.Equal(time.Unix(1764500000, 0)) {
		t.Errorf("legacy %+v", units[2])
	}
}

func TestParseTimestamp_Formats(t *testing.T) {
	if got := parseTimestamp("Thu 2026-12-03 08:00:00 UTC"); got.IsZero() {
		t.Error("human format not parsed")
	}
	if !parseTimestamp("n/a").IsZero() || !parseTimestamp("").IsZero() {
		t.Error("empty should be zero")
	}
}
