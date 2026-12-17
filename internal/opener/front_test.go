package opener

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type upstream struct {
	srv    *httptest.Server
	hosts  chan string
	closed chan struct{}
}

func newUpstream(t *testing.T, body string) *upstream {
	t.Helper()
	u := &upstream{hosts: make(chan string, 16), closed: make(chan struct{})}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.hosts <- r.Host
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) session(token string) *session {
	addr := u.srv.Listener.Addr().String()
	var d net.Dialer
	s := newSession(token, func(ctx context.Context, _, _ string) (net.Conn, error) { return d.DialContext(ctx, "tcp", addr) }, func() { close(u.closed) })
	go func() {
		<-u.closed
		close(s.done)
	}()
	return s
}

type harness struct {
	f   *front
	srv *httptest.Server
	jar *http.Cookie
}

func newHarness(t *testing.T, servers []Server, first *session) *harness {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h := &harness{}
	h.srv = httptest.NewUnstartedServer(nil)
	port := h.srv.Listener.Addr().(*net.TCPAddr).Port
	h.f = newFront(ctx, Options{Name: "a", Out: io.Discard, Servers: servers}, port, first)
	h.srv.Config.Handler = h.f
	h.srv.Start()
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) do(t *testing.T, method, path, body string, edit func(*http.Request)) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, h.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if h.jar != nil {
		req.AddCookie(h.jar)
	}
	if edit != nil {
		edit(req)
	}
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	for _, c := range res.Cookies() {
		if c.Name == h.f.cookie {
			h.jar = c
		}
	}
	return res
}

func switchReq(h *harness) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Origin", h.f.origin)
		r.Header.Set("X-Vpswatch-Write", "1")
		r.Header.Set("Content-Type", "application/json")
	}
}

var twoServers = []Server{{Name: "a", Target: "root@a"}, {Name: "b", Target: "root@b"}}

func TestFront_ProxiesWithTheBrowserHostAndGrantsTheCookieOnlyForTheLaunchToken(t *testing.T) {
	a := newUpstream(t, "from a")
	h := newHarness(t, twoServers, a.session("tok-a"))

	res := h.do(t, http.MethodGet, "/?t=wrong", "", nil)
	b, _ := io.ReadAll(res.Body)
	if string(b) != "from a" || h.jar != nil {
		t.Fatalf("body %q, cookie %v", b, h.jar)
	}
	if got := <-a.hosts; got != h.srv.Listener.Addr().String() {
		t.Errorf("upstream host %q", got)
	}
	if res := h.do(t, http.MethodGet, "/__opener/servers", "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("servers without cookie: %d", res.StatusCode)
	}

	h.do(t, http.MethodGet, "/?t=tok-a", "", nil)
	<-a.hosts
	if h.jar == nil || h.jar.HttpOnly != true || h.jar.Path != openerPath {
		t.Fatalf("cookie %+v", h.jar)
	}
	res = h.do(t, http.MethodGet, "/__opener/servers", "", nil)
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || strings.Contains(string(raw), "root@") {
		t.Fatalf("servers %d %s", res.StatusCode, raw)
	}
	var v serversView
	if err := json.Unmarshal(raw, &v); err != nil || v.Current != "a" || len(v.Servers) != 2 || v.Servers[1].Name != "b" {
		t.Errorf("view %+v %v", v, err)
	}

	jar := h.jar
	h.jar = nil
	h.do(t, http.MethodGet, "/?t=tok-a", "", nil)
	<-a.hosts
	if h.jar != nil {
		t.Error("the launch token granted the cookie twice")
	}
	h.jar = jar
}

func TestFront_SwitchRejectsBadRequestsAndUnsavedNames(t *testing.T) {
	a := newUpstream(t, "from a")
	h := newHarness(t, twoServers, a.session("tok-a"))
	started := 0
	h.f.start = func(context.Context, Options, int) (*session, error) {
		started++
		return nil, errors.New("not expected")
	}
	h.do(t, http.MethodGet, "/?t=tok-a", "", nil)
	<-a.hosts

	cases := []struct {
		name string
		body string
		edit func(*http.Request)
		want int
	}{
		{"wrong origin", `{"name":"b"}`, func(r *http.Request) { switchReq(h)(r); r.Header.Set("Origin", "http://127.0.0.1:1") }, http.StatusForbidden},
		{"no origin", `{"name":"b"}`, func(r *http.Request) { switchReq(h)(r); r.Header.Del("Origin") }, http.StatusForbidden},
		{"no write header", `{"name":"b"}`, func(r *http.Request) { switchReq(h)(r); r.Header.Del("X-Vpswatch-Write") }, http.StatusForbidden},
		{"unsaved name", `{"name":"root@evil"}`, switchReq(h), http.StatusNotFound},
		{"bad body", `nope`, switchReq(h), http.StatusBadRequest},
	}
	for _, c := range cases {
		if res := h.do(t, http.MethodPost, "/__opener/switch", c.body, c.edit); res.StatusCode != c.want {
			t.Errorf("%s: got %d want %d", c.name, res.StatusCode, c.want)
		}
	}
	h.jar = nil
	if res := h.do(t, http.MethodPost, "/__opener/switch", `{"name":"b"}`, switchReq(h)); res.StatusCode != http.StatusForbidden {
		t.Errorf("no cookie: %d", res.StatusCode)
	}
	if started != 0 {
		t.Errorf("started %d sessions", started)
	}
}

func TestFront_SwitchMovesTrafficToTheNewServerAndClosesTheOld(t *testing.T) {
	a := newUpstream(t, "from a")
	b := newUpstream(t, "from b")
	h := newHarness(t, twoServers, a.session("tok-a"))
	var got Options
	h.f.start = func(_ context.Context, o Options, _ int) (*session, error) {
		got = o
		return b.session("tok-b"), nil
	}
	h.do(t, http.MethodGet, "/?t=tok-a", "", nil)
	<-a.hosts

	res := h.do(t, http.MethodPost, "/__opener/switch", `{"name":"b"}`, switchReq(h))
	var out map[string]string
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != http.StatusOK || out["url"] != "/?t=tok-b" || got.Target != "root@b" {
		t.Fatalf("switch %d %v target %q", res.StatusCode, out, got.Target)
	}
	<-a.closed
	res = h.do(t, http.MethodGet, "/?t=tok-b", "", nil)
	body, _ := io.ReadAll(res.Body)
	if string(body) != "from b" {
		t.Errorf("after switch: %q", body)
	}
	var v serversView
	_ = json.NewDecoder(h.do(t, http.MethodGet, "/__opener/servers", "", nil).Body).Decode(&v)
	if v.Current != "b" {
		t.Errorf("current %q", v.Current)
	}
}

func TestFront_NoSavedServersHidesTheOpenerEndpoints(t *testing.T) {
	a := newUpstream(t, "from a")
	h := newHarness(t, nil, a.session("tok-a"))
	h.do(t, http.MethodGet, "/?t=tok-a", "", nil)
	<-a.hosts
	if res := h.do(t, http.MethodGet, "/__opener/servers", "", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("got %d", res.StatusCode)
	}
}

func TestFront_LaunchTokenGrantsTheCookieOnlyWithinItsLifetime(t *testing.T) {
	a := newUpstream(t, "from a")
	h := newHarness(t, twoServers, a.session("tok-a"))
	h.f.now = func() time.Time { return time.Now().Add(2 * grantTTL) }
	h.do(t, http.MethodGet, "/?t=tok-a", "", nil)
	<-a.hosts
	if h.jar != nil {
		t.Error("an expired launch token granted the cookie")
	}
	if !strings.HasSuffix(h.f.cookie, strconv.Itoa(h.srv.Listener.Addr().(*net.TCPAddr).Port)) {
		t.Errorf("cookie name %q is not scoped to the port", h.f.cookie)
	}
}

func TestFront_CLIUpdateNeedsTheWriteGuardsAndReportsTheInstalledVersion(t *testing.T) {
	a := newUpstream(t, "from a")
	h := newHarness(t, nil, a.session("tok-a"))
	calls := 0
	h.f.o.CLI = &CLI{
		Status: func() CLIStatus { return CLIStatus{Version: "v0.5.0-rc.8", Latest: "v0.5.0-rc.9"} },
		Update: func(context.Context) (CLIStatus, error) {
			calls++
			return CLIStatus{Version: "v0.5.0-rc.8", Latest: "v0.5.0-rc.9", Installed: "v0.5.0-rc.9"}, nil
		},
	}
	if res := h.do(t, http.MethodGet, "/__opener/cli", "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("cli without cookie: %d", res.StatusCode)
	}
	h.do(t, http.MethodGet, "/?t=tok-a", "", nil)
	<-a.hosts

	var st CLIStatus
	res := h.do(t, http.MethodGet, "/__opener/cli", "", nil)
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil || st.Latest != "v0.5.0-rc.9" {
		t.Fatalf("cli %d %+v %v", res.StatusCode, st, err)
	}
	if res := h.do(t, http.MethodGet, "/__opener/servers", "", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("servers with no saved servers: %d", res.StatusCode)
	}
	if res := h.do(t, http.MethodPost, "/__opener/update", "", func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }); res.StatusCode != http.StatusForbidden {
		t.Errorf("update from another origin: %d", res.StatusCode)
	}
	if res := h.do(t, http.MethodGet, "/__opener/update", "", switchReq(h)); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("update by GET: %d", res.StatusCode)
	}
	if calls != 0 {
		t.Fatalf("guarded requests ran the update %d times", calls)
	}
	res = h.do(t, http.MethodPost, "/__opener/update", "", switchReq(h))
	var out struct {
		Status CLIStatus `json:"status"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != http.StatusOK || out.Status.Installed != "v0.5.0-rc.9" || calls != 1 {
		t.Errorf("update %d %+v %v calls %d", res.StatusCode, out, err, calls)
	}
}
