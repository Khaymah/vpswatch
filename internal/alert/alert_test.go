package alert

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestLimiter_CooldownAndHourlyCap(t *testing.T) {
	l := &Limiter{Cooldown: 10 * time.Minute, MaxPerHour: 2}
	now := time.Unix(1764600000, 0)
	if !l.Allow("a", now, false) || l.Allow("a", now.Add(time.Minute), false) {
		t.Fatal("cooldown not applied")
	}
	if !l.Allow("b", now, false) || l.Allow("c", now, false) {
		t.Fatal("hourly cap not applied")
	}
	if !l.Allow("crit", now, true) {
		t.Fatal("urgent alert blocked by hourly cap")
	}
	if !l.Allow("c", now.Add(61*time.Minute), false) {
		t.Fatal("cap did not reset after an hour")
	}
}

func TestLimiter_PrunesExpiredKeys(t *testing.T) {
	l := &Limiter{Cooldown: time.Minute}
	now := time.Unix(1764600000, 0)
	for i := 0; i < 1000; i++ {
		l.Allow(string(rune(i+1000)), now.Add(time.Duration(i)*time.Minute), false)
	}
	if len(l.last) > pruneAbove+1 {
		t.Errorf("limiter kept %d keys", len(l.last))
	}
}

type fakeSender struct {
	mu   sync.Mutex
	msgs []string
}

func (f *fakeSender) Send(_ context.Context, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, text)
	return nil
}

func TestNotifier_FiltersBySeverity(t *testing.T) {
	s := &fakeSender{}
	n := NewNotifier(s, &Limiter{Cooldown: time.Minute}, model.SeverityWarning, "vps1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go n.Run(ctx)
	now := time.Unix(1764600000, 0)
	n.Notify(model.Event{At: now, Kind: model.EventFileChanged, Severity: model.SeverityInfo, Path: "/etc/x"})
	n.Notify(model.Event{At: now, Kind: model.EventUnitFailed, Severity: model.SeverityCritical, GroupKey: "nginx.service", Detail: "unit entered failed state"})
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.mu.Lock()
		got := append([]string(nil), s.msgs...)
		s.mu.Unlock()
		if len(got) == 1 {
			if !strings.Contains(got[0], "CRITICAL") || !strings.Contains(got[0], "nginx.service") {
				t.Errorf("message %q", got[0])
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("got %d messages", len(got))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTelegram_Send_PostsFormAndHidesCredentialOnError(t *testing.T) {
	var gotPath, gotChat string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotPath, gotChat = r.URL.Path, r.PostForm.Get("chat_id")
	}))
	defer srv.Close()
	f := filepath.Join(t.TempDir(), "cred")
	if err := os.WriteFile(f, []byte("123:abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tg, err := NewTelegram(srv.URL, f, "42")
	if err != nil {
		t.Fatal(err)
	}
	if err := tg.Send(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/bot123:abc/sendMessage" || gotChat != "42" {
		t.Errorf("path %q chat %q", gotPath, gotChat)
	}
	tg.apiURL = "http://127.0.0.1:1"
	err = tg.Send(context.Background(), "hi")
	if err == nil || strings.Contains(err.Error(), "123:abc") {
		t.Errorf("error leaks credential or is nil: %v", err)
	}
}

func TestNewTelegram_RejectsWorldReadableCredential(t *testing.T) {
	f := filepath.Join(t.TempDir(), "cred")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTelegram("https://api.telegram.org", f, "42"); err == nil {
		t.Fatal("expected error")
	}
}
