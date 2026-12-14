package web

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
	"time"
)

const publicHost = "vps.example.com"

func remoteServer(t *testing.T) (http.Handler, *Sessions) {
	t.Helper()
	srv, ss, _ := newTestServer()
	u, _ := url.Parse("https://" + publicHost)
	return srv.RemoteHandler(u, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}), ss
}

func reqFrom(method, target, host, remote string, cookies ...*http.Cookie) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.Host, r.RemoteAddr = host, remote
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestRemote_LoginTokenFlow(t *testing.T) {
	h, ss := remoteServer(t)
	tok := ss.MintLogin(publicHost)
	rec := serve(h, reqFrom("GET", "/?t="+tok, publicHost, "203.0.113.5:4000"))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("exchange: %d", rec.Code)
	}
	c := rec.Result().Cookies()
	if len(c) != 1 || c[0].Name != "__Host-vpswatch" || !c[0].Secure || !c[0].HttpOnly || c[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie %+v", c)
	}
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Error("missing HSTS")
	}
	if rec := serve(h, reqFrom("GET", "/api/memory", publicHost, "203.0.113.5:4000", c[0])); rec.Code != http.StatusOK {
		t.Errorf("api with session: %d", rec.Code)
	}
	if rec := serve(h, reqFrom("GET", "/?t="+tok, publicHost, "203.0.113.5:4000")); rec.Code != http.StatusUnauthorized {
		t.Errorf("token reuse: %d", rec.Code)
	}
}

func TestRemote_RejectsForeignHostAndLocalTokens(t *testing.T) {
	h, ss := remoteServer(t)
	if rec := serve(h, reqFrom("GET", "/", "evil.com", "203.0.113.5:4000")); rec.Code != http.StatusForbidden {
		t.Errorf("foreign host: %d", rec.Code)
	}
	if rec := serve(h, reqFrom("GET", "/", "127.0.0.1:5555", "203.0.113.5:4000")); rec.Code != http.StatusForbidden {
		t.Errorf("loopback host on remote listener: %d", rec.Code)
	}
	local, _ := ss.Mint(publicHost)
	if rec := serve(h, reqFrom("GET", "/?t="+local, publicHost, "203.0.113.5:4000")); rec.Code != http.StatusUnauthorized {
		t.Errorf("ssh launch token accepted remotely: %d", rec.Code)
	}
}

func TestRemote_RemoteSessionNotValidLocally(t *testing.T) {
	srv, ss, _ := newTestServer()
	tok := ss.MintLogin(testHost)
	if rec := do(srv.Handler(), "GET", "/?t="+tok, testHost); rec.Code != http.StatusUnauthorized {
		t.Errorf("login token accepted on the ssh listener: %d", rec.Code)
	}
}

func TestRemote_RateLimitsExchangePerClient(t *testing.T) {
	h, _ := remoteServer(t)
	var last int
	for i := 0; i < 11; i++ {
		last = serve(h, reqFrom("GET", "/?t=bad", publicHost, "203.0.113.5:4000")).Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("11th attempt: %d", last)
	}
	if rec := serve(h, reqFrom("GET", "/?t=bad", publicHost, "203.0.113.6:4000")); rec.Code != http.StatusUnauthorized {
		t.Errorf("other client limited: %d", rec.Code)
	}
}

func TestClientIP_TrustsForwardedOnlyFromProxies(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	r := reqFrom("GET", "/", publicHost, "10.0.0.2:5000")
	r.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.9")
	if got := clientIP(r, trusted); got != "198.51.100.7" {
		t.Errorf("via proxy: %s", got)
	}
	r = reqFrom("GET", "/", publicHost, "203.0.113.5:5000")
	r.Header.Set("X-Forwarded-For", "1.1.1.1")
	if got := clientIP(r, trusted); got != "203.0.113.5" {
		t.Errorf("spoofed header trusted: %s", got)
	}
}

func TestSessions_RemoteLimits(t *testing.T) {
	now := time.Unix(1000, 0)
	s := NewSessions(time.Minute, 15*time.Minute).WithRemote(10*time.Minute, time.Hour, 2*time.Hour)
	s.now = func() time.Time { return now }
	tok := s.MintLogin(publicHost)
	now = now.Add(9 * time.Minute)
	sid, ok := s.Exchange(tok, publicHost, true)
	if !ok {
		t.Fatal("login within ttl rejected")
	}
	for i := 0; i < 3; i++ {
		now = now.Add(50 * time.Minute)
		if i < 2 && !s.Valid(sid, publicHost, true) {
			t.Fatalf("active session expired at step %d", i)
		}
	}
	if s.Valid(sid, publicHost, true) {
		t.Error("session outlived session_max")
	}
	s.Revoke(0)
	tok = s.MintLogin(publicHost)
	sid, _ = s.Exchange(tok, publicHost, true)
	s.Revoke(0)
	if !s.Valid(sid, publicHost, true) {
		t.Error("launch revoke dropped a remote session")
	}
	if s.RevokeAll() != 1 || s.Valid(sid, publicHost, true) {
		t.Error("revoke all failed")
	}
}

func TestAttemptLimiter_CapsTrackedClients(t *testing.T) {
	l := newAttemptLimiter(10, time.Minute)
	now := time.Unix(1000, 0)
	for i := 0; i < maxTrackedClients; i++ {
		l.allow(netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}).String(), now)
	}
	if l.allow("203.0.113.9", now) {
		t.Error("new client allowed past the tracking cap")
	}
	if !l.allow("203.0.113.9", now.Add(2*time.Minute)) {
		t.Error("cap did not clear after the window")
	}
}

func TestClientIP_JoinsRepeatedForwardedHeaders(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	r := reqFrom("GET", "/", publicHost, "10.0.0.2:5000")
	r.Header.Add("X-Forwarded-For", "6.6.6.6")
	r.Header.Add("X-Forwarded-For", "198.51.100.7")
	if got := clientIP(r, trusted); got != "198.51.100.7" {
		t.Errorf("got %s", got)
	}
}
