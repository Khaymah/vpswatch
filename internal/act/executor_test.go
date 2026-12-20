//go:build linux

package act

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fakeSys struct {
	now    time.Time
	ran    [][]string
	as     []*Account
	code   int
	out    string
	runErr error
	chkErr error
	block  bool
	delay  time.Duration
}

func newExec(t *testing.T, l Allowlist, cfg string, f *fakeSys) *Executor {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if cfg != "" {
		if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return &Executor{
		Allowlist: func() (Allowlist, error) { return l, nil },
		Config:    cfgPath,
		StateDir:  filepath.Join(dir, "state"),
		AgentUID:  uint32(os.Getuid()),
		Now:       func() time.Time { return f.now },
		Timeout:   50 * time.Millisecond,
		Check: func(_ context.Context, a Action) (*Account, error) {
			if f.chkErr != nil {
				return nil, f.chkErr
			}
			if a.Verb == PM2Restart {
				return &Account{UID: 1000, GID: 1000, Home: "/home/deploy", Name: "deploy"}, nil
			}
			return nil, nil
		},
		Run: func(ctx context.Context, st Step) (int, []byte, error) {
			f.ran = append(f.ran, st.Argv)
			f.as = append(f.as, st.As)
			if f.block {
				<-ctx.Done()
				return -1, nil, ctx.Err()
			}
			if f.delay > 0 {
				select {
				case <-time.After(f.delay):
				case <-ctx.Done():
					return -1, nil, ctx.Err()
				}
			}
			return f.code, []byte(f.out), f.runErr
		},
	}
}

var testList = Allowlist{Actions: []Action{
	{ID: "shop", Verb: PM2Restart, Target: "shop-api", User: "deploy", PM2Bin: "/usr/bin/pm2"},
	{ID: "redis", Verb: UnitRestart, Target: "redis-server.service"},
	{ID: "nginx", Verb: NginxReload},
}}

func runReq(id string) Request {
	a, _ := testList.Find(id)
	return Request{V: Version, Op: OpRun, ID: id, Hash: a.Hash(), Source: SourceDashboard}
}

func TestHandle_RunsTheListedSteps(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0), out: "token=abc123 done\n"}
	e := newExec(t, testList, "", f)
	resp := e.Handle(context.Background(), runReq("shop"))
	if resp.Error != "" || resp.Record == nil || !resp.Record.OK {
		t.Fatalf("resp %+v", resp)
	}
	if len(f.ran) != 1 || strings.Join(f.ran[0], " ") != "/usr/bin/pm2 restart shop-api" {
		t.Fatalf("ran %v", f.ran)
	}
	if f.as[0] == nil || f.as[0].UID != 1000 {
		t.Fatalf("pm2 must run as the app user: %+v", f.as[0])
	}
	if strings.Contains(resp.Record.Output, "abc123") {
		t.Fatalf("output not masked: %q", resp.Record.Output)
	}
	if len(resp.Record.RunID) != 16 {
		t.Fatalf("run id %q", resp.Record.RunID)
	}
	logResp := e.Handle(context.Background(), Request{V: Version, Op: OpLog})
	if len(logResp.Records) != 1 || logResp.Records[0].ID != "shop" {
		t.Fatalf("log %+v", logResp)
	}
}

func TestHandle_NginxStopsWhenTheTestFails(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0), code: 1, out: "nginx: [emerg] unknown directive\n"}
	e := newExec(t, testList, "", f)
	resp := e.Handle(context.Background(), runReq("nginx"))
	if resp.Record == nil || resp.Record.OK || resp.Record.ExitCode != 1 {
		t.Fatalf("resp %+v", resp)
	}
	if len(f.ran) != 1 || f.ran[0][0] != "nginx" {
		t.Fatalf("reload ran after a failed test: %v", f.ran)
	}
	if f.as[0] != nil {
		t.Fatal("nginx must run as root, not as an app user")
	}
}

func TestHandle_Refuses(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := map[string]struct {
		req  Request
		list Allowlist
		cfg  string
	}{
		"old version":    {req: Request{V: 0, Op: OpRun, ID: "shop"}, list: testList},
		"unknown op":     {req: Request{V: Version, Op: "shell"}, list: testList},
		"not listed":     {req: Request{V: Version, Op: OpRun, ID: "ghost", Hash: "x"}, list: testList},
		"hash changed":   {req: Request{V: Version, Op: OpRun, ID: "shop", Hash: "deadbeef"}, list: testList},
		"listener is on": {req: runReq("redis"), list: testList, cfg: "web:\n  listen: 127.0.0.1:8080\n  public_url: https://vps.example.com\n"},
	}
	for name, c := range cases {
		f := &fakeSys{now: now}
		e := newExec(t, c.list, c.cfg, f)
		resp := e.Handle(context.Background(), c.req)
		if resp.Error == "" || strings.Contains(resp.Error, "config:") {
			t.Errorf("%s: %q", name, resp.Error)
		}
		if len(f.ran) != 0 {
			t.Errorf("%s: ran %v", name, f.ran)
		}
	}
}

func TestHandle_ListenerAllowedByOptIn(t *testing.T) {
	l := testList
	l.AllowWithListener = true
	f := &fakeSys{now: time.Unix(1_700_000_000, 0)}
	e := newExec(t, l, "web:\n  listen: 127.0.0.1:8080\n  public_url: https://vps.example.com\n", f)
	if resp := e.Handle(context.Background(), runReq("redis")); resp.Error != "" {
		t.Fatal(resp.Error)
	}
}

func TestHandle_RateLimits(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0)}
	big := Allowlist{}
	for i := 0; i < MaxPerHour+1; i++ {
		big.Actions = append(big.Actions, Action{ID: "u" + string(rune('a'+i)), Verb: UnitRestart, Target: "app" + string(rune('a'+i)) + ".service"})
	}
	e := newExec(t, big, "", f)
	req := func(i int) Request {
		a := big.Actions[i]
		return Request{V: Version, Op: OpRun, ID: a.ID, Hash: a.Hash()}
	}
	if resp := e.Handle(context.Background(), req(0)); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	f.now = f.now.Add(time.Minute)
	if resp := e.Handle(context.Background(), req(0)); !strings.Contains(resp.Error, "ago") {
		t.Fatalf("same action within the gap: %+v", resp)
	}
	for i := 1; i < MaxPerHour; i++ {
		if resp := e.Handle(context.Background(), req(i)); resp.Error != "" {
			t.Fatalf("run %d: %s", i, resp.Error)
		}
	}
	if resp := e.Handle(context.Background(), req(MaxPerHour)); !strings.Contains(resp.Error, "an hour") {
		t.Fatalf("over the hourly cap: %+v", resp)
	}
	f.now = f.now.Add(time.Hour)
	if resp := e.Handle(context.Background(), req(MaxPerHour)); resp.Error != "" {
		t.Fatalf("after an hour: %s", resp.Error)
	}
}

func TestHandle_FailedCheckSpendsNoSlot(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0), chkErr: errors.New("act: the pm2 daemon of deploy is not running")}
	e := newExec(t, testList, "", f)
	for range MaxPerHour + 1 {
		resp := e.Handle(context.Background(), runReq("shop"))
		if resp.Record == nil || resp.Record.OK || !strings.Contains(resp.Record.Error, "daemon") || len(f.ran) != 0 {
			t.Fatalf("resp %+v ran %v", resp, f.ran)
		}
	}
	f.chkErr = nil
	if resp := e.Handle(context.Background(), runReq("shop")); resp.Record == nil || !resp.Record.OK {
		t.Fatalf("after the daemon is back: %+v", resp)
	}
}

func TestHandle_OneDeadlineForAllSteps(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0), delay: 30 * time.Millisecond}
	e := newExec(t, testList, "", f)
	resp := e.Handle(context.Background(), runReq("nginx"))
	if resp.Record == nil || resp.Record.OK || resp.Record.Error != "act: timed out" || len(f.ran) != 2 {
		t.Fatalf("resp %+v ran %v", resp, f.ran)
	}
}

func TestHandle_AuditsStartThenResult(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0)}
	e := newExec(t, testList, "", f)
	run := e.Handle(context.Background(), runReq("redis"))
	b, err := os.ReadFile(filepath.Join(e.StateDir, "audit.log"))
	if err != nil || bytes.Count(b, []byte("\n")) != 2 || !bytes.Contains(b, []byte("started")) {
		t.Fatalf("audit %q %v", b, err)
	}
	log := e.Handle(context.Background(), Request{V: Version, Op: OpLog})
	if len(log.Records) != 1 || !log.Records[0].OK || log.Records[0].RunID != run.Record.RunID {
		t.Fatalf("log %+v", log.Records)
	}
}

func TestHandle_RateStateFailsClosed(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0)}
	e := newExec(t, testList, "", f)
	if err := os.MkdirAll(e.StateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.StateDir, "runs.json"), []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	if resp := e.Handle(context.Background(), runReq("redis")); !strings.Contains(resp.Error, "damaged") || len(f.ran) != 0 {
		t.Fatalf("resp %+v", resp)
	}
}

func TestHandle_ClockGoingBackKeepsTheLimit(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0)}
	e := newExec(t, testList, "", f)
	if resp := e.Handle(context.Background(), runReq("redis")); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	f.now = f.now.Add(-time.Hour)
	if resp := e.Handle(context.Background(), runReq("redis")); !strings.Contains(resp.Error, "ago") {
		t.Fatalf("resp %+v", resp)
	}
}

func TestTailBuffer_KeepsTheEnd(t *testing.T) {
	tb := &tailBuffer{max: 8}
	for _, s := range []string{"abc", "defgh", "ijk", "0123456789xyz"} {
		if n, _ := tb.Write([]byte(s)); n != len(s) {
			t.Fatalf("short write %d", n)
		}
	}
	if string(tb.Bytes()) != "56789xyz" {
		t.Fatalf("got %q", tb.Bytes())
	}
}

func TestNearestDir(t *testing.T) {
	dir := t.TempDir()
	for pat, want := range map[string]string{
		filepath.Join(dir, "missing", "*.conf"): dir,
		filepath.Join(dir, "*.conf"):            dir,
		filepath.Join(dir, "a.conf"):            dir,
	} {
		if got := nearestDir(pat); got != want {
			t.Fatalf("%s: got %s want %s", pat, got, want)
		}
	}
}

func TestHandle_TimesOut(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0), block: true}
	e := newExec(t, testList, "", f)
	resp := e.Handle(context.Background(), runReq("redis"))
	if resp.Record == nil || resp.Record.OK || resp.Record.Error != "act: timed out" {
		t.Fatalf("resp %+v", resp)
	}
}

func TestHandle_OneAtATime(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0)}
	e := newExec(t, testList, "", f)
	if err := os.MkdirAll(e.StateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(e.StateDir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if resp := e.Handle(context.Background(), runReq("redis")); !strings.Contains(resp.Error, "another action") {
		t.Fatalf("resp %+v", resp)
	}
}

func socketPair(t *testing.T) (*net.UnixConn, *net.UnixConn) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	conn := func(fd int) *net.UnixConn {
		f := os.NewFile(uintptr(fd), "pair")
		c, err := net.FileConn(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		return c.(*net.UnixConn)
	}
	return conn(fds[0]), conn(fds[1])
}

func TestServe_ChecksThePeer(t *testing.T) {
	f := &fakeSys{now: time.Unix(1_700_000_000, 0)}
	e := newExec(t, testList, "", f)
	e.AgentUID = uint32(os.Getuid()) + 1
	a, b := socketPair(t)
	defer func() { _ = b.Close() }()
	_ = json.NewEncoder(b).Encode(runReq("redis"))
	if err := e.Serve(context.Background(), a); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("err %v", err)
	}
	if len(f.ran) != 0 {
		t.Fatal("ran for a stranger")
	}

	e.AgentUID = uint32(os.Getuid())
	a, b = socketPair(t)
	defer func() { _ = b.Close() }()
	_ = json.NewEncoder(b).Encode(runReq("redis"))
	if err := e.Serve(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.NewDecoder(b).Decode(&resp); err != nil || resp.Record == nil || !resp.Record.OK {
		t.Fatalf("resp %+v err %v", resp, err)
	}
}

func TestNginxRefs(t *testing.T) {
	conf := []byte(`load_module /usr/lib/nginx/modules/ngx_stream_module.so;
# include /home/evil/*.conf;
http { include mime.types; include "/etc/nginx/conf.d/*.conf";
  server { listen 80; } # include nope;
  include /etc/nginx/sites-enabled/*;
}`)
	got := nginxRefs(conf)
	want := []string{"/usr/lib/nginx/modules/ngx_stream_module.so", "mime.types", "/etc/nginx/conf.d/*.conf", "/etc/nginx/sites-enabled/*"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}

func TestCleanOutput_CapsAndMasks(t *testing.T) {
	long := bytes.Repeat([]byte("line password=hunter2\n"), 1000)
	got := cleanOutput(string(long))
	if len(got) > MaxOutput || strings.Contains(got, "hunter2") {
		t.Fatalf("len %d: %q", len(got), got[:80])
	}
}

func TestCleanOutput_KeepsDetailAndDropsTables(t *testing.T) {
	out := "[PM2] Applying action restartProcessId on app [est8-server](ids: [ 2 ])\n[PM2] [est8-server](2) \u2713\n\u250c\u2500\u2500\u252c\u2500\u2500\u2510\n\u2502 2  \u2502 est8-server \u2502\n\u2514\u2500\u2500\u2534\u2500\u2500\u2518\nnginx: [emerg] unknown directive \"proxy_pas\" in /www/server/panel/vhost/nginx/shop.conf:42\nAuthorization: Bearer abc.def"
	got := cleanOutput(out)
	for _, want := range []string{"est8-server](2)", "shop.conf:42", `"proxy_pas"`} {
		if !strings.Contains(got, want) {
			t.Errorf("lost %q in %q", want, got)
		}
	}
	if strings.Contains(got, "\u2502") || strings.Contains(got, "abc.def") {
		t.Errorf("kept a table row or a secret: %q", got)
	}
}

func TestNginxTree_MissingConfSaysWhatToSet(t *testing.T) {
	err := NginxTree(filepath.Join(t.TempDir(), "nginx.conf"))
	if err == nil || !strings.Contains(err.Error(), "set conf") {
		t.Fatalf("got %v", err)
	}
}
