package alert

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/model"
)

type fakeSender struct {
	mu   sync.Mutex
	msgs []string
	err  error
}

func (f *fakeSender) Send(_ context.Context, m Message, lang string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m.Text(lang))
	return f.err
}

func (f *fakeSender) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.msgs...)
}

func drain(d *Dispatcher) {
	for {
		select {
		case j := <-d.queue:
			d.record(j.target.Channel.ID, j.target.Sender.Send(context.Background(), j.msg, j.lang))
		default:
			return
		}
	}
}

func insight(id, sev string, items int) model.Insight {
	i := model.Insight{ID: id, Kind: id, Severity: sev, Title: model.Text{AR: "عنوان " + id, EN: "title " + id}, Why: model.Text{AR: "سبب", EN: "why"}, Action: model.Text{AR: "حل", EN: "fix"}, Commands: []string{"pm2 restart x"}}
	for n := 0; n < items; n++ {
		i.Items = append(i.Items, model.InsightItem{Subject: "app", Detail: model.Text{AR: "متوقف", EN: "stopped"}})
	}
	return i
}

func TestDispatcher_NewOnceThenRecovered(t *testing.T) {
	all, crit := &fakeSender{}, &fakeSender{}
	file := filepath.Join(t.TempDir(), "state.json")
	opts := Options{Host: "vps1", Language: "ar", MinSeverity: model.SeverityWarning, Cooldown: time.Minute, MaxPerHour: 50, Targets: []Target{
		{Channel: config.Channel{ID: "all", Enabled: true, Language: "en"}, Sender: all},
		{Channel: config.Channel{ID: "crit", Enabled: true, MinSeverity: model.SeverityCritical}, Sender: crit},
		{Channel: config.Channel{ID: "off", Enabled: false}, Sender: &fakeSender{}},
	}}
	d := NewDispatcher(file, opts)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	list := []model.Insight{insight("broken_sites", model.SeverityCritical, 2), insight("stopped_apps", model.SeverityWarning, 1), insight("unused_apps", model.SeverityInfo, 1)}
	d.Insights(now, list)
	d.Insights(now.Add(time.Minute), list)
	drain(d)
	if got := all.got(); len(got) != 2 || !strings.Contains(got[0], "[URGENT] vps1") || !strings.Contains(got[0], "title broken_sites") || !strings.Contains(got[0], "pm2 restart x") {
		t.Fatalf("all channel got %q", got)
	}
	if got := crit.got(); len(got) != 1 || !strings.Contains(got[0], "[عاجل] vps1") || !strings.Contains(got[0], "ما العمل: حل") {
		t.Fatalf("critical channel got %q", got)
	}
	d2 := NewDispatcher(file, opts)
	d2.Insights(now.Add(2*time.Minute), list)
	drain(d2)
	if len(all.got()) != 2 {
		t.Errorf("a restart announced open problems again: %q", all.got())
	}
	d2.Insights(now.Add(3*time.Minute), list[1:])
	drain(d2)
	if len(all.got()) != 2 {
		t.Error("recovery announced after one missing evaluation")
	}
	d2.Insights(now.Add(4*time.Minute), list[1:])
	drain(d2)
	got := all.got()
	if len(got) != 3 || !strings.Contains(got[2], "[RESOLVED] vps1") || !strings.Contains(got[2], "title broken_sites") {
		t.Fatalf("recovery: %q", got)
	}
	if len(crit.got()) != 2 {
		t.Errorf("critical channel recovery: %q", crit.got())
	}
	grown := insight("stopped_apps", model.SeverityWarning, 3)
	d2.Insights(now.Add(10*time.Minute), []model.Insight{grown, list[2]})
	drain(d2)
	if len(all.got()) != 4 {
		t.Errorf("a problem that grew was not announced again: %d messages", len(all.got()))
	}
}

func TestDispatcher_QuietHoursDelayButNeverDropCriticals(t *testing.T) {
	s := &fakeSender{}
	d := NewDispatcher("", Options{Host: "h", Language: "ar", MinSeverity: model.SeverityWarning, Cooldown: time.Minute, MaxPerHour: 50,
		Targets: []Target{{Channel: config.Channel{ID: "night", Enabled: true, QuietFrom: "23:00", QuietTo: "07:00", Kinds: []string{"stopped_apps", "broken_sites"}}, Sender: s}}})
	night := time.Date(2026, 12, 3, 23, 30, 0, 0, time.UTC)
	warn, other := insight("stopped_apps", model.SeverityWarning, 1), insight("disk_filling", model.SeverityWarning, 0)
	d.Insights(night, []model.Insight{warn, other})
	drain(d)
	if len(s.got()) != 0 {
		t.Fatalf("sent during quiet hours: %q", s.got())
	}
	d.Insights(night.Add(time.Hour), []model.Insight{warn, other, insight("broken_sites", model.SeverityCritical, 1)})
	drain(d)
	if got := s.got(); len(got) != 1 || !strings.Contains(got[0], "broken_sites") {
		t.Fatalf("critical during quiet hours: %q", got)
	}
	d.Insights(time.Date(2026, 12, 4, 7, 1, 0, 0, time.UTC), []model.Insight{warn, other})
	drain(d)
	if got := s.got(); len(got) != 2 || !strings.Contains(got[1], "stopped_apps") {
		t.Fatalf("after quiet hours: %q", got)
	}
}

func TestDispatcher_TestMessageAndStatusNeverLeakTheAddress(t *testing.T) {
	var body map[string]string
	ok := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
	}))
	defer ok.Close()
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	defer down.Close()
	d := NewDispatcher("", Options{Host: "h", Language: "ar", MinSeverity: model.SeverityWarning, Cooldown: time.Minute, MaxPerHour: 5, Targets: []Target{
		{Channel: config.Channel{ID: "good", Type: config.ChannelSlack, Enabled: true}, Sender: jsonHook{client: ok.Client(), url: ok.URL + "/services/private-part", field: "text"}},
		{Channel: config.Channel{ID: "bad", Type: config.ChannelDiscord, Enabled: true}, Sender: jsonHook{client: down.Client(), url: down.URL + "/api/webhooks/private-part", field: "content"}},
		{Channel: config.Channel{ID: "empty", Type: config.ChannelWebhook, Enabled: true}},
	}})
	if err := d.Test(context.Background(), "good"); err != nil || !strings.Contains(body["text"], "رسالة تجريبية") {
		t.Fatalf("test message: %v %q", err, body)
	}
	err := d.Test(context.Background(), "bad")
	if err == nil || strings.Contains(err.Error(), "private-part") || !strings.Contains(err.Error(), "404") {
		t.Fatalf("failure text: %v", err)
	}
	if err := d.Test(context.Background(), "empty"); err == nil {
		t.Error("a channel without an address accepted a test")
	}
	if err := d.Test(context.Background(), "nope"); err == nil {
		t.Error("unknown channel accepted")
	}
	for _, st := range d.Status() {
		if strings.Contains(st.LastError, "private-part") || strings.Contains(st.LastError, "127.0.0.1") {
			t.Errorf("status leaks the address: %+v", st)
		}
		if st.ID == "bad" && !st.Failing() {
			t.Errorf("bad channel not marked failing: %+v", st)
		}
		if st.ID == "good" && st.Failing() {
			t.Errorf("good channel marked failing: %+v", st)
		}
	}
}

func TestPublicClient_RefusesInternalAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	err := post(context.Background(), PublicClient(), srv.URL, "application/json", []byte("{}"))
	if !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("loopback was reachable: %v", err)
	}
	for _, addr := range []string{"127.0.0.1:80", "10.0.0.5:443", "192.168.1.1:443", "169.254.169.254:80", "100.64.1.2:443", "[::1]:443", "[fd00::1]:443", "[::ffff:10.0.0.1]:443", "0.0.0.0:80", "not-an-ip:80",
		"[64:ff9b::a00:1]:443", "[2002:a00:1::1]:443", "[2001::1]:443", "198.18.0.1:80", "240.0.0.1:80", "192.0.0.8:80", "0.1.2.3:80", "168.63.129.16:80", "[fec0::1]:80"} {
		if publicAddr(addr) == nil {
			t.Errorf("%s passed as public", addr)
		}
	}
	for _, addr := range []string{"93.184.216.34:443", "[2606:2800:220:1:248:1893:25c8:1946]:443"} {
		if err := publicAddr(addr); err != nil {
			t.Errorf("%s refused: %v", addr, err)
		}
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest", http.StatusFound)
	}))
	defer redirect.Close()
	c := redirect.Client()
	c.CheckRedirect = PublicClient().CheckRedirect
	if err := post(context.Background(), c, redirect.URL, "application/json", nil); err == nil || !strings.Contains(err.Error(), "302") {
		t.Errorf("a redirect was followed: %v", err)
	}
}

func TestSenders_ShapePerChannel(t *testing.T) {
	var path, ctype string
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		path, ctype = r.URL.Path, r.Header.Get("Content-Type")
		raw, _ = io.ReadAll(r.Body)
	}))
	defer srv.Close()
	m := FromInsight(insight("broken_sites", model.SeverityCritical, 1), "h", time.Unix(1764600000, 0))
	tg := telegram{client: srv.Client(), apiURL: srv.URL, credential: "12345:xxxxxxxxxxxxxxxxxxxx", chatID: "42"}
	if err := tg.Send(context.Background(), m, "ar"); err != nil || path != "/bot12345:xxxxxxxxxxxxxxxxxxxx/sendMessage" || !strings.Contains(string(raw), "chat_id=42") {
		t.Errorf("telegram: %v %s %s", err, path, raw)
	}
	hook := jsonHook{client: srv.Client(), url: srv.URL + "/hook"}
	if err := hook.Send(context.Background(), m, "ar"); err != nil || ctype != "application/json" {
		t.Fatalf("webhook: %v %s", err, ctype)
	}
	var p Payload
	if json.Unmarshal(raw, &p) != nil || p.Kind != "broken_sites" || p.Title.EN == "" || len(p.Items) != 1 || p.Recovered {
		t.Errorf("webhook payload %s", raw)
	}
	if _, err := NewSender(config.Channel{ID: "d", Type: config.ChannelDiscord}, "https://example.com/api/webhooks/1/x", "", srv.Client()); err == nil {
		t.Error("a discord channel accepted another host")
	}
	long := insight("x", model.SeverityWarning, 0)
	long.Why = model.Text{AR: strings.Repeat("ع", 5000)}
	if txt := FromInsight(long, "h", time.Now()).Text("ar"); len(txt) > maxText+4 || !strings.HasSuffix(txt, "…") {
		t.Errorf("long text not clipped: %d bytes", len(txt))
	}
}

func TestDispatcher_AnnounceReachesEveryEnabledChannelAndChatTextIsNeutral(t *testing.T) {
	strict, off := &fakeSender{}, &fakeSender{}
	d := NewDispatcher("", Options{Host: "h", Language: "en", MinSeverity: model.SeverityCritical, Cooldown: time.Minute, MaxPerHour: 1, Targets: []Target{
		{Channel: config.Channel{ID: "strict", Enabled: true, MinSeverity: model.SeverityCritical, QuietFrom: "00:00", QuietTo: "23:59", Kinds: []string{"broken_sites"}}, Sender: strict},
		{Channel: config.Channel{ID: "off", Enabled: false}, Sender: off},
	}})
	d.Announce(model.Event{At: time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC), Kind: model.EventSettingsChanged, Severity: model.SeverityWarning, Text: model.Text{EN: "settings changed (alerts)"}})
	drain(d)
	if got := strict.got(); len(got) != 1 || !strings.Contains(got[0], "settings changed") {
		t.Errorf("announce skipped a channel because of its filters: %q", got)
	}
	if len(off.got()) != 0 {
		t.Error("a disabled channel was used")
	}
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
	}))
	defer srv.Close()
	m := FromInsight(insight("stopped_apps", model.SeverityWarning, 0), "h", time.Now())
	m.Title = model.Text{EN: "@everyone <!channel> <https://evil.example|click> stopped"}
	for _, field := range []string{"content", "text"} {
		if err := (jsonHook{client: srv.Client(), url: srv.URL, field: field}).Send(context.Background(), m, "en"); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(bodies[0], `"allowed_mentions":{"parse":[]}`) || strings.Contains(bodies[0], "@everyone") {
		t.Errorf("discord body can mention everyone: %s", bodies[0])
	}
	var slack map[string]string
	_ = json.Unmarshal([]byte(bodies[1]), &slack)
	if strings.Contains(slack["text"], "<!channel>") || strings.Contains(slack["text"], "<https://") || !strings.Contains(slack["text"], "&lt;!channel&gt;") {
		t.Errorf("slack text keeps control sequences: %s", slack["text"])
	}
}
