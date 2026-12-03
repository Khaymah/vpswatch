package accesslog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseLine_CombinedFormat(t *testing.T) {
	line := `203.0.113.9 - - [03/Dec/2026:12:50:47 +0100] "GET /api/orders/12345/items?token=abc&x=1 HTTP/1.1" 502 157 "https://shop.example.com/cart" "Mozilla/5.0 (Windows NT 10.0)"` + "\n"
	h, ok := ParseLine(line)
	if !ok {
		t.Fatal("not parsed")
	}
	if h.Path != "/api/orders/:id/items" || h.Status != 502 || h.Bot {
		t.Errorf("got %+v", h)
	}
	if h.At.UTC().Format(time.RFC3339) != "2026-12-03T11:50:47Z" {
		t.Errorf("time %s", h.At.UTC())
	}
	if strings.Contains(fmt.Sprintf("%+v", h), "203.0.113.9") || strings.Contains(h.Path, "token") {
		t.Error("client address or query string kept")
	}
}

func TestParseLine_BotsAndGarbage(t *testing.T) {
	bot, ok := ParseLine(`1.2.3.4 - - [03/Dec/2026:12:00:00 +0000] "GET / HTTP/1.1" 200 5 "-" "Mozilla/5.0 (compatible; Googlebot/2.1)"`)
	if !ok || !bot.Bot {
		t.Errorf("bot %+v %v", bot, ok)
	}
	for _, bad := range []string{"", "garbage", `1.2.3.4 - - [bad time] "GET / HTTP/1.1" 200 1`, `1.2.3.4 - - [03/Dec/2026:12:00:00 +0000] "GET / HTTP/1.1" abc 1`} {
		if _, ok := ParseLine(bad); ok {
			t.Errorf("parsed %q", bad)
		}
	}
	if h, ok := ParseLine(`1.2.3.4 - - [03/Dec/2026:12:00:00 +0000] "\x16\x03\x01" 400 0 "-" "-"`); !ok || h.Path != "-" {
		t.Errorf("binary request %+v %v", h, ok)
	}
}

func line(at time.Time, path string, status int, ua string) string {
	return fmt.Sprintf(`9.9.9.9 - - [%s] "GET %s HTTP/1.1" %d 10 "-" "%s"`+"\n", at.Format(timeLayout), path, status, ua)
}

func TestTailer_IncrementalAndRotation(t *testing.T) {
	root := t.TempDir()
	p := "var/log/site.log"
	full := filepath.Join(root, p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	write := func(flag int, s string) {
		f, err := os.OpenFile(full, flag|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.WriteString(s)
		_ = f.Close()
	}
	write(os.O_TRUNC, line(now.Add(-2*time.Hour), "/a", 200, "Mozilla")+line(now.Add(-time.Hour), "/a", 500, "Mozilla")+line(now.Add(-30*time.Minute), "/b", 200, "Googlebot"))
	tl := NewTailer(root)
	tl.Poll([]string{p})
	s, ok := tl.Summary(p, now, 5)
	if !ok || s.Requests24h != 3 || s.BotRequests24h != 1 || s.Errors5xx24h != 1 {
		t.Fatalf("first pass %+v %v", s, ok)
	}
	if len(s.TopPaths) != 1 || s.TopPaths[0].Path != "/a" || s.TopPaths[0].Requests != 2 || s.TopPaths[0].Errors5xx != 1 {
		t.Errorf("top paths %+v", s.TopPaths)
	}
	if !s.LastHumanAt.Equal(now.Add(-time.Hour)) {
		t.Errorf("last human %s", s.LastHumanAt)
	}
	write(os.O_APPEND, line(now, "/c", 200, "Mozilla"))
	tl.Poll([]string{p})
	if s, _ := tl.Summary(p, now, 5); s.Requests24h != 4 || !s.LastRequestAt.Equal(now) {
		t.Errorf("after append %+v", s)
	}
	write(os.O_TRUNC, line(now, "/d", 200, "Mozilla"))
	tl.Poll([]string{p})
	if s, _ := tl.Summary(p, now, 5); s.Requests24h != 5 {
		t.Errorf("after truncate %+v", s)
	}
	tl.Poll(nil)
	if _, ok := tl.Summary(p, now, 5); ok {
		t.Error("dropped file still tracked")
	}
}

func TestTailer_EmptyLogUsesNoRequest(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "empty.log"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tl := NewTailer(root)
	tl.Poll([]string{"empty.log", "missing.log"})
	if s, ok := tl.Summary("empty.log", time.Now(), 5); !ok || !s.LastRequestAt.IsZero() {
		t.Errorf("empty log %+v %v", s, ok)
	}
	if _, ok := tl.Summary("missing.log", time.Now(), 5); ok {
		t.Error("missing log has a summary")
	}
}
