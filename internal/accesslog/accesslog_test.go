package accesslog

import (
	"fmt"
	"os"
	"os/exec"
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

func TestParseLine_ForgedTimeInRemoteUser(t *testing.T) {
	for _, forged := range []string{"01/Jan/1960:00:00:00 +0000", "01/Jan/2999:00:00:00 +0000"} {
		h, ok := ParseLine(`1.2.3.4 - a [` + forged + `]:x [03/Dec/2026:12:00:00 +0000] "GET / HTTP/1.1" 200 5 "-" "Mozilla"`)
		if !ok || h.At.UTC().Format(time.RFC3339) != "2026-12-03T12:00:00Z" {
			t.Errorf("forged %s: got %+v %v", forged, h, ok)
		}
	}
	if _, ok := ParseLine(`1.2.3.4 - - [03/Dec/2026:12:00:00 +0000] x "GET / HTTP/1.1" 200 5`); ok {
		t.Error("time not next to the request was accepted")
	}
}

func TestCleanPath_MasksSecretsAndControls(t *testing.T) {
	cases := map[string]string{
		"/reset/Xy7kQ2mN9pL4vT8wZa1B":                    "/reset/:id",
		"/share/abcdefghijklmnopqrstuvwxyzabcdefgh":      "/share/:id",
		"/blog/how-to-install-nginx-on-ubuntu-server":    "/blog/how-to-install-nginx-on-ubuntu-server",
		"/u/550e8400-e29b-41d4-a716-446655440000/avatar": "/u/:id/avatar",
		"/a\u202eb\x00c\x1b[31m":                         "/abc[31m",
	}
	for in, want := range cases {
		if got := cleanPath(in); got != want {
			t.Errorf("cleanPath(%q) = %q, want %q", in, got, want)
		}
	}
	long := cleanPath("/" + strings.Repeat("\u0639", 200))
	if len(long) > maxPath || !strings.HasSuffix(long, "\u0639") || strings.ContainsRune(long, '\uFFFD') {
		t.Errorf("long path cut inside a rune: %d bytes", len(long))
	}
}

func TestStats_HostileTimesAndPathFlood(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	s := newStats()
	s.add(Hit{At: now.Add(-time.Minute), Path: "/real", Status: 200}, now)
	s.add(Hit{At: time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC), Path: "/old", Status: 200}, now)
	s.add(Hit{At: now.Add(900 * 24 * time.Hour), Path: "/future", Status: 200}, now)
	s.add(Hit{At: now.Add(-72 * time.Hour), Path: "/stale", Status: 500}, now)
	sum := s.Summary(now, 5)
	if sum.Requests24h != 1 || !sum.LastRequestAt.Equal(now.Add(-time.Minute)) || len(sum.TopPaths) != 1 || sum.TopPaths[0].Path != "/real" {
		t.Fatalf("hostile times changed the stats: %+v", sum)
	}
	s.add(Hit{At: now, Path: "/real", Status: 200}, now)
	for i := range 5 * maxPaths {
		s.add(Hit{At: now, Path: fmt.Sprintf("/junk-%d-x", i), Status: 404}, now)
	}
	s.add(Hit{At: now, Path: "/late", Status: 200}, now)
	s.add(Hit{At: now, Path: "/late", Status: 200}, now)
	if len(s.paths) > maxPaths {
		t.Errorf("%d paths kept, cap is %d", len(s.paths), maxPaths)
	}
	top := s.Summary(now, 2).TopPaths
	if len(top) != 2 || top[0].Path != "/late" || top[1].Path != "/real" {
		t.Errorf("real paths lost to the flood: %+v", top)
	}
}

func TestTailer_OverlongLineAndNoNewline(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, "big.log")
	now := time.Now().Truncate(time.Second)
	body := line(now, "/a", 200, "Mozilla") + strings.Repeat("x", 3*maxLine) + "\n" + line(now, "/b", 200, "Mozilla") + strings.Repeat("y", 2*maxLine)
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	tl := NewTailer(root)
	tl.Poll([]string{"big.log"})
	if s, _ := tl.Summary("big.log", now, 5); s.Requests24h != 2 {
		t.Fatalf("got %d requests around an overlong line", s.Requests24h)
	}
	if got := tl.files["big.log"].offset; got != int64(len(body)) {
		t.Errorf("offset %d, want %d: an unterminated long line is read again on every pass", got, len(body))
	}
	f, err := os.OpenFile(full, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("tail\n" + line(now, "/c", 200, "Mozilla") + `9.9.9.9 - - [`)
	_ = f.Close()
	tl.Poll([]string{"big.log"})
	if s, _ := tl.Summary("big.log", now, 5); s.Requests24h != 3 {
		t.Errorf("got %d requests after the long line ended", s.Requests24h)
	}
	if got := tl.files["big.log"].offset; got != int64(len(body)+len("tail\n")+len(line(now, "/c", 200, "Mozilla"))) {
		t.Errorf("offset %d moved past a line that is still being written", got)
	}
}

func TestTailer_FIFODoesNotBlock(t *testing.T) {
	root := t.TempDir()
	if err := exec.Command("mkfifo", filepath.Join(root, "pipe.log")).Run(); err != nil {
		t.Skip("mkfifo not available")
	}
	done := make(chan struct{})
	go func() {
		NewTailer(root).Poll([]string{"pipe.log"})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Poll blocked on a FIFO")
	}
}

func FuzzParseAndAdd(f *testing.F) {
	f.Add(`1.2.3.4 - - [03/Dec/2026:12:00:00 +0000] "GET /a?b HTTP/1.1" 200 5 "-" "Mozilla"`)
	f.Add(`1.2.3.4 - a [01/Jan/1960:00:00:00 +0000]:x [01/Jan/0001:00:00:00 +0000] "GET / HTTP/1.1" 200 5`)
	f.Add(`[31/Dec/9999:23:59:59 -1200] "" 599`)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, in string) {
		s := newStats()
		if h, ok := ParseLine(in); ok {
			s.add(h, now)
			if len(h.Path) > maxPath {
				t.Errorf("path of %d bytes", len(h.Path))
			}
		}
		_ = s.Summary(now, 20)
	})
}

func TestParseLine_RequestTimeWhenTheFormatHasIt(t *testing.T) {
	base := `203.0.113.9 - - [03/Dec/2026:12:50:47 +0000] "GET /checkout HTTP/1.1" 200 157 "-" "Mozilla/5.0"`
	cases := []struct {
		tail  string
		ms    int
		timed bool
	}{
		{"", 0, false},
		{" 1.250", 1250, true},
		{" rt=0.042 uct=0.001", 42, true},
		{` "198.51.100.7" 0.300 0.290`, 300, true},
		{" request_time=2.000", 2000, true},
		{" 2.31", 0, false},
		{" 12", 0, false},
		{" rt=-", 0, false},
		{" 99999.000", 0, false},
	}
	for _, c := range cases {
		h, ok := ParseLine(base + c.tail)
		if !ok || h.Timed != c.timed || h.Millis != c.ms {
			t.Errorf("%q: ok=%v %+v", c.tail, ok, h)
		}
	}
}

func TestStats_SlowestPathsNeedEnoughTimedRequests(t *testing.T) {
	now := time.Date(2026, 12, 3, 13, 0, 0, 0, time.UTC)
	s := newStats()
	hit := func(path string, ms int, n int) {
		for i := 0; i < n; i++ {
			s.add(Hit{At: now.Add(-time.Minute), Path: path, Status: 200, Millis: ms, Timed: true}, now)
		}
	}
	hit("/report", 4000, 6)
	hit("/", 20, 50)
	hit("/once", 9000, 2)
	s.add(Hit{At: now.Add(-time.Minute), Path: "/untimed", Status: 200}, now)
	sum := s.Summary(now, 10)
	if len(sum.SlowPaths) != 2 || sum.SlowPaths[0].Path != "/report" || sum.SlowPaths[0].AvgMillis != 4000 || sum.SlowPaths[0].MaxMillis != 4000 || sum.SlowPaths[0].Timed != 6 || sum.SlowPaths[1].Path != "/" {
		t.Errorf("slow paths %+v", sum.SlowPaths)
	}
	for _, p := range sum.TopPaths {
		if p.Path == "/untimed" && (p.Timed != 0 || p.AvgMillis != 0) {
			t.Errorf("untimed path got a time: %+v", p)
		}
	}
}

func TestStats_RequestTimePercentiles(t *testing.T) {
	now := time.Date(2026, 12, 3, 13, 0, 0, 0, time.UTC)
	s := newStats()
	add := func(path string, ms, n int) {
		for i := 0; i < n; i++ {
			s.add(Hit{At: now.Add(-time.Minute), Path: path, Status: 200, Millis: ms, Timed: true}, now)
		}
	}
	add("/", 40, 90)
	add("/report", 3000, 9)
	add("/export", 45000, 1)
	sum := s.Summary(now, 10)
	if sum.TimedRequests != 100 || sum.P50Millis != 50 || sum.P95Millis != 5000 {
		t.Errorf("site percentiles %+v", sum)
	}
	for _, p := range sum.TopPaths {
		switch p.Path {
		case "/":
			if p.P95Millis != 40 {
				t.Errorf("a percentile above the slowest request: %+v", p)
			}
		case "/export":
			if p.P95Millis != 45000 {
				t.Errorf("export %+v", p)
			}
		}
	}
	few := newStats()
	few.add(Hit{At: now.Add(-time.Minute), Path: "/", Status: 200, Millis: 10, Timed: true}, now)
	if got := few.Summary(now, 10); got.TimedRequests != 0 || got.P95Millis != 0 {
		t.Errorf("percentiles from too few requests: %+v", got)
	}
}
