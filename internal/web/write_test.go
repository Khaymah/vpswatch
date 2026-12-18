package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/ipc"
)

type writeAgent struct {
	method string
	params map[string]any
	err    error
	calls  int
	within time.Duration
}

func (a *writeAgent) Call(ctx context.Context, method string, params, out any) error {
	a.calls++
	a.within, _ = ipc.Timeout(ctx)
	a.method = method
	b, _ := json.Marshal(params)
	a.params = map[string]any{}
	_ = json.Unmarshal(b, &a.params)
	if a.err != nil {
		return a.err
	}
	if method == ipc.MethodActionsList {
		return json.Unmarshal([]byte(`{"history":[{"id":"redis","ok":false,"output":"secret-ish","error":"boom"}]}`), out)
	}
	return json.Unmarshal([]byte(`{"ok":true}`), out)
}

func post(h http.Handler, target, host, body string, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var okHeaders = map[string]string{"Content-Type": "application/json", writeHeader: "1", "Origin": "http://" + testHost, "Sec-Fetch-Site": "same-origin"}

func with(base map[string]string, k, v string) map[string]string {
	out := map[string]string{}
	for key, val := range base {
		out[key] = val
	}
	if v == "" {
		delete(out, k)
	} else {
		out[k] = v
	}
	return out
}

func TestWrite_GuardsOnTheLocalSite(t *testing.T) {
	agent := &writeAgent{}
	ss := NewSessions(time.Minute, time.Minute)
	srv := New(agent, ss)
	h := srv.Handler()
	cookie := login(t, srv, ss)
	body := `{"settings":{"language":"en"}}`
	cases := []struct {
		name    string
		target  string
		headers map[string]string
		cookies []*http.Cookie
		want    int
	}{
		{"no session", "/api/settings", okHeaders, nil, http.StatusUnauthorized},
		{"no write header", "/api/settings", with(okHeaders, writeHeader, ""), []*http.Cookie{cookie}, http.StatusForbidden},
		{"form content type", "/api/settings", with(okHeaders, "Content-Type", "application/x-www-form-urlencoded"), []*http.Cookie{cookie}, http.StatusUnsupportedMediaType},
		{"foreign origin", "/api/settings", with(okHeaders, "Origin", "https://evil.example"), []*http.Cookie{cookie}, http.StatusForbidden},
		{"null origin", "/api/settings", with(okHeaders, "Origin", "null"), []*http.Cookie{cookie}, http.StatusForbidden},
		{"cross-site fetch", "/api/settings", with(okHeaders, "Sec-Fetch-Site", "cross-site"), []*http.Cookie{cookie}, http.StatusForbidden},
		{"read path", "/api/live", okHeaders, []*http.Cookie{cookie}, http.StatusMethodNotAllowed},
		{"unknown write path", "/api/settings/other", okHeaders, []*http.Cookie{cookie}, http.StatusMethodNotAllowed},
		{"chat without write header", "/api/chat/send", with(okHeaders, writeHeader, ""), []*http.Cookie{cookie}, http.StatusForbidden},
		{"chat delete cross-site", "/api/chat/delete", with(okHeaders, "Origin", "https://evil.example"), []*http.Cookie{cookie}, http.StatusForbidden},
	}
	for _, c := range cases {
		if rec := post(h, c.target, testHost, body, c.headers, c.cookies...); rec.Code != c.want {
			t.Errorf("%s: got %d, want %d (%s)", c.name, rec.Code, c.want, rec.Body)
		}
	}
	if agent.calls != 0 {
		t.Fatalf("a refused write reached the agent %d times", agent.calls)
	}
	rec := post(h, "/api/settings", testHost, body, okHeaders, cookie)
	if rec.Code != http.StatusOK || agent.method != ipc.MethodSettingsSet || !strings.HasPrefix(agent.params["actor"].(string), "web-") {
		t.Fatalf("good write: %d %s %+v", rec.Code, rec.Body, agent.params)
	}
	if rec := post(h, "/api/settings", testHost, body, with(okHeaders, "Origin", ""), cookie); rec.Code != http.StatusOK {
		t.Errorf("a same-site client without an Origin header was refused: %d", rec.Code)
	}
	if rec := post(h, "/api/settings", testHost, `{"settings":{},"actor":"root"}`, okHeaders, cookie); rec.Code != http.StatusBadRequest {
		t.Errorf("a body with an actor field was accepted: %d", rec.Code)
	}
	if rec := post(h, "/api/settings", testHost, `{"settings":"`+strings.Repeat("x", maxWriteBody)+`"}`, okHeaders, cookie); rec.Code != http.StatusBadRequest {
		t.Errorf("an oversized body was accepted: %d", rec.Code)
	}
	agent.err = ipc.Invalid(errors.New("config: language must be ar or en"))
	if rec := post(h, "/api/settings", testHost, body, okHeaders, cookie); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "language must be ar or en") || strings.Contains(rec.Body.String(), "config:") {
		t.Errorf("validation error: %d %s", rec.Code, rec.Body)
	}
	agent.err = ipc.Conflict(errors.New("settings: changed since they were loaded"))
	if rec := post(h, "/api/settings", testHost, `{"settings":{"language":"en"},"revision":"r1"}`, okHeaders, cookie); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "settings_changed") || agent.params["revision"] != "r1" {
		t.Errorf("stale save: %d %s %+v", rec.Code, rec.Body, agent.params)
	}
	agent.err = nil
	if rec := post(h, "/api/insights/explain", testHost, `{"id":"disk_filling","lang":"ar"}`, okHeaders, cookie); rec.Code != http.StatusOK || agent.method != ipc.MethodInsightExplain || agent.within < 90*time.Second {
		t.Errorf("explain: %d %s within %s", rec.Code, agent.method, agent.within)
	}
	if rec := post(h, "/api/chat/send", testHost, `{"conversation_id":3,"text":"why slow?","page":"/apps","lang":"en"}`, okHeaders, cookie); rec.Code != http.StatusOK || agent.method != ipc.MethodChatSend || agent.within < 3*time.Minute || agent.params["text"] != "why slow?" || agent.params["conversation_id"] != float64(3) {
		t.Errorf("chat send: %d %s within %s %+v", rec.Code, agent.method, agent.within, agent.params)
	}
	if rec := post(h, "/api/chat/send", testHost, `{"conversation_id":-1,"text":"x"}`, okHeaders, cookie); rec.Code != http.StatusBadRequest {
		t.Errorf("negative conversation: %d", rec.Code)
	}
	if rec := post(h, "/api/chat/delete", testHost, `{"all":true}`, okHeaders, cookie); rec.Code != http.StatusOK || agent.method != ipc.MethodChatDelete || agent.params["all"] != true {
		t.Errorf("chat delete: %d %+v", rec.Code, agent.params)
	}
	if rec := post(h, "/api/insights/ignore", testHost, `{"id":"unused_apps","days":7}`, okHeaders, cookie); rec.Code != http.StatusOK || agent.method != ipc.MethodInsightIgnore || agent.params["id"] != "unused_apps" {
		t.Errorf("ignore: %d %+v", rec.Code, agent.params)
	}
	if rec := post(h, "/api/settings/test", testHost, `{"id":"team"}`, okHeaders, cookie); rec.Code != http.StatusOK || agent.method != ipc.MethodChannelTest || agent.within < 15*time.Second {
		t.Errorf("channel test: %d %s", rec.Code, agent.method)
	}
	limited := false
	for i := 0; i < writesPerMinute+2; i++ {
		if post(h, "/api/settings/reset", testHost, `{}`, okHeaders, cookie).Code == http.StatusTooManyRequests {
			limited = true
		}
	}
	if !limited {
		t.Error("writes were never rate limited")
	}
}

func TestWrite_RemoteNeedsAFreshSession(t *testing.T) {
	agent := &writeAgent{}
	ss := NewSessions(time.Minute, time.Minute)
	srv := New(agent, ss)
	u, _ := url.Parse("https://" + publicHost)
	h := srv.RemoteHandler(u, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
	rec := serve(h, reqFrom("GET", "/?t="+ss.MintLogin(publicHost), publicHost, "203.0.113.5:4000"))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login: %d", rec.Code)
	}
	cookie := rec.Result().Cookies()[0]
	headers := with(okHeaders, "Origin", "https://"+publicHost)
	if rec := post(h, "/api/settings", publicHost, `{"settings":{}}`, headers, cookie); rec.Code != http.StatusOK {
		t.Fatalf("fresh session: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, "/api/settings", publicHost, `{"settings":{}}`, with(headers, "Origin", "http://"+publicHost), cookie); rec.Code != http.StatusForbidden {
		t.Errorf("a plain-http origin was accepted on an https site: %d", rec.Code)
	}
	srv.now = func() time.Time { return time.Now().Add(freshFor + time.Minute) }
	rec = post(h, "/api/settings", publicHost, `{"settings":{}}`, headers, cookie)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), ReauthRequired) {
		t.Errorf("an old remote session could write: %d %s", rec.Code, rec.Body)
	}
	if agent.calls != 1 {
		t.Errorf("agent calls %d", agent.calls)
	}
}

type streamAgent struct{ err error }

func (a streamAgent) Call(ctx context.Context, _ string, _, out any) error {
	on := ipc.Events(ctx)
	on(json.RawMessage(`{"type":"tool","name":"list_apps"}`))
	on(json.RawMessage(`{"type":"text","text":"hi"}`))
	if a.err != nil {
		return a.err
	}
	return json.Unmarshal([]byte(`{"conversation_id":4}`), out)
}

func TestChatSend_StreamsEventsThenTheResultOrError(t *testing.T) {
	ss := NewSessions(time.Minute, time.Minute)
	for _, c := range []struct {
		err  error
		last string
	}{
		{nil, `{"result":{"conversation_id":4}}`},
		{ipc.Invalid(errors.New("the hourly limit of chat messages is reached")), `{"error":{"kind":"invalid","message":"the hourly limit of chat messages is reached"}}`},
		{errors.New("boom"), `{"error":{"kind":"down"}}`},
	} {
		srv := New(streamAgent{err: c.err}, ss)
		cookie := login(t, srv, ss)
		rec := post(srv.Handler(), "/api/chat/send", testHost, `{"text":"hi"}`, okHeaders, cookie)
		lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/x-ndjson" || rec.Header().Get("X-Accel-Buffering") != "no" || len(lines) != 3 {
			t.Fatalf("%v: %d %v %q", c.err, rec.Code, rec.Header(), rec.Body)
		}
		if lines[0] != `{"event":{"type":"tool","name":"list_apps"}}` || lines[2] != c.last {
			t.Errorf("%v: lines %q", c.err, lines)
		}
	}
}

func TestActions_LocalSiteOnly(t *testing.T) {
	agent := &writeAgent{}
	ss := NewSessions(time.Minute, time.Minute)
	srv := New(agent, ss)
	h := srv.Handler()
	cookie := login(t, srv, ss)
	if rec := post(h, "/api/actions/prepare", testHost, `{"id":"redis"}`, with(okHeaders, writeHeader, ""), cookie); rec.Code != http.StatusForbidden || agent.calls != 0 {
		t.Fatalf("prepare without the write header: %d", rec.Code)
	}
	if rec := post(h, "/api/actions/prepare", testHost, `{"id":"redis","session":"web-other"}`, okHeaders, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("a body naming the session was accepted: %d", rec.Code)
	}
	rec := post(h, "/api/actions/prepare", testHost, `{"id":"redis"}`, okHeaders, cookie)
	if rec.Code != http.StatusOK || agent.method != ipc.MethodActionPrepare || agent.params["id"] != "redis" || !strings.HasPrefix(agent.params["session"].(string), "web-") {
		t.Fatalf("prepare: %d %s %+v", rec.Code, rec.Body, agent.params)
	}
	session := agent.params["session"]
	rec = post(h, "/api/actions/run", testHost, `{"id":"redis","nonce":"n1","source":"chat"}`, okHeaders, cookie)
	if rec.Code != http.StatusOK || agent.method != ipc.MethodActionRun || agent.params["nonce"] != "n1" || agent.params["session"] != session || agent.within < 90*time.Second {
		t.Fatalf("run: %d %s %+v within %s", rec.Code, rec.Body, agent.params, agent.within)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/actions", nil)
	req.Host = testHost
	req.AddCookie(cookie)
	got := httptest.NewRecorder()
	h.ServeHTTP(got, req)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"ssh":true`) || agent.method != ipc.MethodActionsList {
		t.Fatalf("list: %d %s", got.Code, got.Body)
	}
}

func TestActions_RemoteSiteIsRefused(t *testing.T) {
	agent := &writeAgent{}
	ss := NewSessions(time.Minute, time.Minute)
	srv := New(agent, ss)
	u, _ := url.Parse("https://" + publicHost)
	h := srv.RemoteHandler(u, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")})
	rec := serve(h, reqFrom("GET", "/?t="+ss.MintLogin(publicHost), publicHost, "203.0.113.5:4000"))
	cookie := rec.Result().Cookies()[0]
	headers := with(okHeaders, "Origin", "https://"+publicHost)
	for _, path := range []string{"/api/actions/prepare", "/api/actions/run"} {
		rec := post(h, path, publicHost, `{"id":"redis","nonce":"n1"}`, headers, cookie)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), SSHOnly) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if agent.calls != 0 {
		t.Fatalf("a remote action reached the agent %d times", agent.calls)
	}
	req := reqFrom("GET", "/api/actions", publicHost, "203.0.113.5:4000")
	req.AddCookie(cookie)
	got := serve(h, req)
	body := got.Body.String()
	if got.Code != http.StatusOK || !strings.Contains(body, `"ssh":false`) || !strings.Contains(body, `"id":"redis"`) || strings.Contains(body, "secret-ish") || strings.Contains(body, "boom") {
		t.Fatalf("list: %d %s", got.Code, body)
	}
}
