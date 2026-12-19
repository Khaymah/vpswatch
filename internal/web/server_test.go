package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

type fakeAgent struct {
	results map[string]any
	calls   []string
}

func (f *fakeAgent) Call(_ context.Context, method string, _, out any) error {
	f.calls = append(f.calls, method)
	v, ok := f.results[method]
	if !ok {
		return ipc.ErrNotFound
	}
	b, _ := json.Marshal(v)
	return json.Unmarshal(b, out)
}

const testHost = "127.0.0.1:5555"

func newTestServer() (*Server, *Sessions, *fakeAgent) {
	fa := &fakeAgent{results: map[string]any{
		ipc.MethodSnapshotGet: model.Snapshot{At: time.Unix(100, 0), Procs: []model.Proc{
			{Key: model.ProcKey{PID: 1}, CPUPct: 1, RSSBytes: 900},
			{Key: model.ProcKey{PID: 2}, CPUPct: 50, RSSBytes: 10},
		}},
		ipc.MethodIncidentsList: []model.Incident{{ID: 3, StartedAt: time.Unix(90, 0)}},
		ipc.MethodMemoryGet:     model.MemReport{TotalBytes: 42},
	}}
	ss := NewSessions(time.Minute, time.Minute)
	return New(fa, ss), ss, fa
}

func do(h http.Handler, method, target, host string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req.Host = host
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func login(t *testing.T, srv *Server, ss *Sessions) *http.Cookie {
	t.Helper()
	tok, _ := ss.Mint(testHost)
	rec := do(srv.Handler(), "GET", "/?t="+tok, testHost)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("exchange: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].Name != "vpswatch_5555" {
		t.Fatalf("cookie %+v", cookies)
	}
	return cookies[0]
}

func TestServer_Secure_RejectsForeignHost(t *testing.T) {
	srv, ss, _ := newTestServer()
	c := login(t, srv, ss)
	for _, host := range []string{"evil.example:5555", "localhost:5555", "127.0.0.1"} {
		if rec := do(srv.Handler(), "GET", "/api/live", host, c); rec.Code != http.StatusForbidden {
			t.Errorf("%s: got %d", host, rec.Code)
		}
	}
}

func TestServer_Secure_RequiresSession(t *testing.T) {
	srv, _, _ := newTestServer()
	rec := do(srv.Handler(), "GET", "/api/live", testHost)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("got %d", rec.Code)
	}
	if rec.Header().Get("Content-Security-Policy") == "" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("security headers missing")
	}
}

func TestServer_Secure_ReadOnly(t *testing.T) {
	srv, ss, _ := newTestServer()
	c := login(t, srv, ss)
	if rec := do(srv.Handler(), "POST", "/api/live", testHost, c); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("got %d", rec.Code)
	}
}

func TestServer_Exchange_BadTokenUnauthorized(t *testing.T) {
	srv, _, _ := newTestServer()
	if rec := do(srv.Handler(), "GET", "/?t=deadbeef", testHost); rec.Code != http.StatusUnauthorized {
		t.Errorf("got %d", rec.Code)
	}
}

func TestServer_Live_TopProcsAndOpenIncident(t *testing.T) {
	srv, ss, _ := newTestServer()
	c := login(t, srv, ss)
	rec := do(srv.Handler(), "GET", "/api/live", testHost, c)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	var v liveView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.ProcCount != 2 || len(v.Procs) != 2 || v.Procs[0].Key.PID != 2 {
		t.Errorf("procs %+v", v.Procs)
	}
	if v.OpenIncident == nil || v.OpenIncident.ID != 3 {
		t.Errorf("open incident %+v", v.OpenIncident)
	}
}

func TestServer_Incident_NotFoundAndBadID(t *testing.T) {
	srv, ss, _ := newTestServer()
	c := login(t, srv, ss)
	if rec := do(srv.Handler(), "GET", "/api/incidents/9", testHost, c); rec.Code != http.StatusNotFound {
		t.Errorf("got %d", rec.Code)
	}
	if rec := do(srv.Handler(), "GET", "/api/incidents/abc", testHost, c); rec.Code != http.StatusBadRequest {
		t.Errorf("got %d", rec.Code)
	}
	for _, bad := range []string{"/api/chats/abc", "/api/chats/0", "/api/chats/-3"} {
		if rec := do(srv.Handler(), "GET", bad, testHost, c); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d", bad, rec.Code)
		}
	}
}

func TestServer_SPA_FallbackServesHTML(t *testing.T) {
	srv, ss, _ := newTestServer()
	c := login(t, srv, ss)
	rec := do(srv.Handler(), "GET", "/memory", testHost, c)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Errorf("got %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestTopProcs_UnionOfCPUAndRSS(t *testing.T) {
	procs := []model.Proc{
		{Key: model.ProcKey{PID: 1}, CPUPct: 9, RSSBytes: 1},
		{Key: model.ProcKey{PID: 2}, CPUPct: 1, RSSBytes: 9},
		{Key: model.ProcKey{PID: 3}, CPUPct: 0, RSSBytes: 0},
	}
	got := TopProcs(procs, 1)
	if len(got) != 2 || got[0].Key.PID != 1 || got[1].Key.PID != 2 {
		t.Errorf("got %+v", got)
	}
}

func TestParseRange_Table(t *testing.T) {
	cases := map[string]time.Duration{"": time.Hour, "6h": 6 * time.Hour, "7d": 7 * 24 * time.Hour, "30m": 30 * time.Minute}
	for in, want := range cases {
		if got, ok := ParseRange(in); !ok || got != want {
			t.Errorf("%q: got %v %v", in, got, ok)
		}
	}
	for _, bad := range []string{"x", "10s", "91d", "-1h", "1.5d"} {
		if _, ok := ParseRange(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestServer_Events_ValidatesQuery(t *testing.T) {
	srv, ss, fa := newTestServer()
	fa.results[ipc.MethodEventsList] = []model.Event{{ID: 1, Kind: model.EventFileChanged}}
	c := login(t, srv, ss)
	if rec := do(srv.Handler(), "GET", "/api/events?range=24h&limit=50", testHost, c); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "file_changed") {
		t.Errorf("got %d %s", rec.Code, rec.Body.String())
	}
	for _, q := range []string{"?limit=0", "?limit=9999", "?range=1s"} {
		if rec := do(srv.Handler(), "GET", "/api/events"+q, testHost, c); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d", q, rec.Code)
		}
	}
}
