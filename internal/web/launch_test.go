package web

import (
	"bufio"
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessions_Exchange_SingleUse(t *testing.T) {
	s := NewSessions(time.Minute, time.Minute)
	tok, _ := s.Mint("127.0.0.1:5000")
	sid, ok := s.Exchange(tok, "127.0.0.1:5000", false)
	if !ok || sid == "" {
		t.Fatal("first exchange should succeed")
	}
	if _, ok := s.Exchange(tok, "127.0.0.1:5000", false); ok {
		t.Error("token reused")
	}
	if !s.Valid(sid, "127.0.0.1:5000", false) {
		t.Error("session should be valid")
	}
}

func TestSessions_Exchange_RejectsExpiredAndWrongHost(t *testing.T) {
	now := time.Unix(1000, 0)
	s := NewSessions(time.Minute, time.Minute)
	s.now = func() time.Time { return now }
	tok, _ := s.Mint("127.0.0.1:5000")
	if _, ok := s.Exchange(tok, "127.0.0.1:5001", false); ok {
		t.Error("wrong host accepted")
	}
	tok, _ = s.Mint("127.0.0.1:5000")
	now = now.Add(61 * time.Second)
	if _, ok := s.Exchange(tok, "127.0.0.1:5000", false); ok {
		t.Error("expired token accepted")
	}
}

func TestSessions_Valid_IdleTimeoutAndRevoke(t *testing.T) {
	now := time.Unix(1000, 0)
	s := NewSessions(time.Minute, 15*time.Minute)
	s.now = func() time.Time { return now }
	tok, id := s.Mint("127.0.0.1:5000")
	sid, _ := s.Exchange(tok, "127.0.0.1:5000", false)
	now = now.Add(10 * time.Minute)
	if !s.Valid(sid, "127.0.0.1:5000", false) {
		t.Fatal("should be valid within idle window")
	}
	if s.Valid(sid, "127.0.0.1:6000", false) {
		t.Error("host mismatch accepted")
	}
	s.Revoke(id)
	if s.Valid(sid, "127.0.0.1:5000", false) {
		t.Error("revoked session still valid")
	}
	tok, _ = s.Mint("127.0.0.1:5000")
	sid, _ = s.Exchange(tok, "127.0.0.1:5000", false)
	now = now.Add(16 * time.Minute)
	if s.Valid(sid, "127.0.0.1:5000", false) {
		t.Error("idle session still valid")
	}
}

func TestParseLaunchLine(t *testing.T) {
	cases := map[string]bool{"launch 8080\n": true, "launch 0\n": false, "launch x\n": false, "mint 80\n": false, "launch 70000\n": false}
	for in, want := range cases {
		if _, ok := parseLaunchLine(in); ok != want {
			t.Errorf("%q: got %v", in, ok)
		}
	}
}

func TestServeLaunch_RevokesOnDisconnect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launch.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSessions(time.Minute, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = ServeLaunch(ctx, ln, s, "vps.example.com") }()

	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte("launch 7000\n")); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.TrimSpace(strings.TrimPrefix(line, "token "))
	sid, ok := s.Exchange(tok, "127.0.0.1:7000", false)
	if !ok {
		t.Fatalf("exchange failed for %q", line)
	}
	_ = conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	for s.Valid(sid, "127.0.0.1:7000", false) {
		if time.Now().After(deadline) {
			t.Fatal("session not revoked after launch disconnect")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func launchCmd(t *testing.T, path, cmd string) string {
	t.Helper()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte(cmd + "\n")); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(conn).ReadString('\n')
	return strings.TrimSpace(line)
}

func TestServeLaunch_LoginSessionsRevoke(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launch.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSessions(time.Minute, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = ServeLaunch(ctx, ln, s, "vps.example.com") }()
	tok, ok := strings.CutPrefix(launchCmd(t, path, "login"), "token ")
	if !ok {
		t.Fatal("no token")
	}
	if _, ok := s.Exchange(tok, "vps.example.com", true); !ok {
		t.Fatal("login token not usable remotely")
	}
	if got := launchCmd(t, path, "sessions"); !strings.Contains(got, `"remote":true`) {
		t.Errorf("sessions: %s", got)
	}
	if got := launchCmd(t, path, "revoke-all"); got != "ok 1" {
		t.Errorf("revoke-all: %s", got)
	}

	path2 := filepath.Join(t.TempDir(), "launch2.sock")
	ln2, _ := net.Listen("unix", path2)
	go func() { _ = ServeLaunch(ctx, ln2, s, "") }()
	if got := launchCmd(t, path2, "login"); !strings.HasPrefix(got, "error") {
		t.Errorf("login with remote off: %s", got)
	}
}
