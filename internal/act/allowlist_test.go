//go:build !windows

package act

import (
	"errors"
	"io/fs"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestParse_AcceptsTheThreeVerbs(t *testing.T) {
	l, err := Parse([]byte(`
allow_with_listener: true
actions:
  - id: restart-shop
    verb: pm2_restart
    target: shop-api
    user: deploy
    pm2_bin: /home/deploy/.nvm/versions/node/v20.11.0/bin/pm2
  - id: restart-redis
    verb: unit_restart
    target: redis-server.service
  - id: reload-nginx
    verb: nginx_reload
`))
	if err != nil {
		t.Fatal(err)
	}
	if !l.AllowWithListener || len(l.Actions) != 3 {
		t.Fatalf("got %+v", l)
	}
	a, ok := l.Find("reload-nginx")
	if !ok || len(a.Steps()) != 2 || a.Steps()[0][0] != "nginx" {
		t.Fatalf("nginx steps: %+v", a.Steps())
	}
	if _, ok := l.Find("nope"); ok {
		t.Fatal("found a missing id")
	}
}

func TestParse_EmptyFileHasNoActions(t *testing.T) {
	l, err := Parse(nil)
	if err != nil || len(l.Actions) != 0 {
		t.Fatalf("got %+v, %v", l, err)
	}
}

func TestParse_Rejects(t *testing.T) {
	pm2 := func(target, user, bin string) string {
		return "actions:\n  - id: a\n    verb: pm2_restart\n    target: \"" + target + "\"\n    user: \"" + user + "\"\n    pm2_bin: \"" + bin + "\"\n"
	}
	unit := func(target string) string {
		return "actions:\n  - id: a\n    verb: unit_restart\n    target: \"" + target + "\"\n"
	}
	const bin = "/usr/bin/pm2"
	cases := map[string]string{
		"unknown field":          "actions:\n  - id: a\n    verb: nginx_reload\n    shell: rm\n",
		"unknown top field":      "run: yes\n",
		"unknown verb":           "actions:\n  - id: a\n    verb: delete\n",
		"bad id":                 "actions:\n  - id: A B\n    verb: nginx_reload\n",
		"duplicate id":           "actions:\n  - id: a\n    verb: nginx_reload\n  - id: a\n    verb: unit_restart\n    target: redis.service\n",
		"duplicate rule":         "actions:\n  - id: a\n    verb: nginx_reload\n  - id: b\n    verb: nginx_reload\n",
		"nginx with target":      "actions:\n  - id: a\n    verb: nginx_reload\n    target: x\n",
		"nginx relative conf":    "actions:\n  - id: a\n    verb: nginx_reload\n    conf: conf/nginx.conf\n",
		"nginx dotdot conf":      "actions:\n  - id: a\n    verb: nginx_reload\n    conf: /www/../etc/nginx.conf\n",
		"nginx conf not .conf":   "actions:\n  - id: a\n    verb: nginx_reload\n    conf: /etc/shadow\n",
		"unit with conf":         "actions:\n  - id: a\n    verb: unit_restart\n    target: redis.service\n    conf: /etc/nginx/nginx.conf\n",
		"pm2 all":                pm2("all", "deploy", bin),
		"pm2 ALL":                pm2("ALL", "deploy", bin),
		"pm2 numeric id":         pm2("3", "deploy", bin),
		"pm2 flag":               pm2("-s", "deploy", bin),
		"pm2 injection":          pm2("a;rm -rf /", "deploy", bin),
		"pm2 space":              pm2("a b", "deploy", bin),
		"pm2 subshell":           pm2("$(id)", "deploy", bin),
		"pm2 root":               pm2("shop", "root", bin),
		"pm2 no user":            pm2("shop", "", bin),
		"pm2 relative bin":       pm2("shop", "deploy", "pm2"),
		"pm2 bin traversal":      pm2("shop", "deploy", "/usr/bin/../../tmp/pm2"),
		"pm2 bin not pm2":        pm2("shop", "deploy", "/bin/sh"),
		"unit target":            unit("reboot.target"),
		"unit poweroff":          unit("poweroff.target"),
		"unit template":          unit("getty@tty1.service"),
		"unit template base":     unit("foo@.service"),
		"unit sshd":              unit("sshd.service"),
		"unit ssh":               unit("ssh.service"),
		"unit vpswatch":          unit("vpswatch-agent.service"),
		"unit systemd":           unit("systemd-journald.service"),
		"unit dbus":              unit("dbus.service"),
		"unit flag":              unit("-.service"),
		"unit path":              unit("/etc/systemd/system/x.service"),
		"unit injection":         unit("x;reboot.service"),
		"unit with user":         "actions:\n  - id: a\n    verb: unit_restart\n    target: redis.service\n    user: deploy\n",
		"too big":                strings.Repeat("#", maxFile+1),
		"not yaml":               "actions: [",
		"actions wrong type":     "actions: yes\n",
		"pm2 missing target":     pm2("", "deploy", bin),
		"unit missing target":    unit(""),
		"unit no service suffix": unit("redis"),
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestHash_ChangesWithWhatRuns(t *testing.T) {
	a := Action{ID: "a", Verb: PM2Restart, Target: "shop", User: "deploy", PM2Bin: "/usr/bin/pm2"}
	h := a.Hash()
	if h != a.Hash() || len(h) != 64 {
		t.Fatalf("hash not stable: %s", h)
	}
	for _, b := range []Action{
		{ID: "a", Verb: PM2Restart, Target: "shop2", User: "deploy", PM2Bin: "/usr/bin/pm2"},
		{ID: "a", Verb: PM2Restart, Target: "shop", User: "other", PM2Bin: "/usr/bin/pm2"},
		{ID: "a", Verb: PM2Restart, Target: "shop", User: "deploy", PM2Bin: "/opt/bin/pm2"},
		{ID: "b", Verb: PM2Restart, Target: "shop", User: "deploy", PM2Bin: "/usr/bin/pm2"},
	} {
		if b.Hash() == h {
			t.Errorf("same hash for %+v", b)
		}
	}
}

func TestNginxConf_DefaultAndOverride(t *testing.T) {
	def := Action{ID: "n", Verb: NginxReload}
	own := Action{ID: "n", Verb: NginxReload, Conf: "/www/server/nginx/conf/nginx.conf"}
	if def.Steps()[0][3] != NginxConf || own.Steps()[0][3] != own.Conf || def.Hash() == own.Hash() {
		t.Fatalf("steps %v %v", def.Steps(), own.Steps())
	}
	if err := own.Validate(); err != nil {
		t.Fatal(err)
	}
}

type fakeInfo struct {
	mode fs.FileMode
	uid  uint32
}

func (f fakeInfo) Name() string       { return "x" }
func (f fakeInfo) Size() int64        { return 0 }
func (f fakeInfo) Mode() fs.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return &syscall.Stat_t{Uid: f.uid} }

func TestRootOwned(t *testing.T) {
	cases := []struct {
		info fakeInfo
		ok   bool
	}{
		{fakeInfo{0o644, 0}, true},
		{fakeInfo{fs.ModeDir | 0o755, 0}, true},
		{fakeInfo{0o600, 0}, true},
		{fakeInfo{0o644, 1000}, false},
		{fakeInfo{0o664, 0}, false},
		{fakeInfo{0o646, 0}, false},
		{fakeInfo{fs.ModeDir | fs.ModeSticky | 0o777, 0}, false},
	}
	for _, c := range cases {
		if err := RootOwned(c.info); (err == nil) != c.ok {
			t.Errorf("%v uid %d: err %v", c.info.mode, c.info.uid, err)
		}
	}
}

func TestLoad_MissingFile(t *testing.T) {
	if _, err := Load(t.TempDir() + "/actions.yaml"); !errors.Is(err, ErrMissing) {
		t.Fatalf("got %v", err)
	}
}
