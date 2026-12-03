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
	sid, ok := s.Exchange(tok, "127.0.0.1:5000")
	if !ok || sid == "" {
		t.Fatal("first exchange should succeed")
	}
	if _, ok := s.Exchange(tok, "127.0.0.1:5000"); ok {
		t.Error("token reused")
	}
	if !s.Valid(sid, "127.0.0.1:5000") {
		t.Error("session should be valid")
	}
}

func TestSessions_Exchange_RejectsExpiredAndWrongHost(t *testing.T) {
	now := time.Unix(1000, 0)
	s := NewSessions(time.Minute, time.Minute)
	s.now = func() time.Time { return now }
	tok, _ := s.Mint("127.0.0.1:5000")
	if _, ok := s.Exchange(tok, "127.0.0.1:5001"); ok {
		t.Error("wrong host accepted")
	}
	tok, _ = s.Mint("127.0.0.1:5000")
	now = now.Add(61 * time.Second)
	if _, ok := s.Exchange(tok, "127.0.0.1:5000"); ok {
		t.Error("expired token accepted")
	}
}

func TestSessions_Valid_IdleTimeoutAndRevoke(t *testing.T) {
	now := time.Unix(1000, 0)
	s := NewSessions(time.Minute, 15*time.Minute)
	s.now = func() time.Time { return now }
	tok, id := s.Mint("127.0.0.1:5000")
	sid, _ := s.Exchange(tok, "127.0.0.1:5000")
	now = now.Add(10 * time.Minute)
	if !s.Valid(sid, "127.0.0.1:5000") {
		t.Fatal("should be valid within idle window")
	}
	if s.Valid(sid, "127.0.0.1:6000") {
		t.Error("host mismatch accepted")
	}
	s.Revoke(id)
	if s.Valid(sid, "127.0.0.1:5000") {
		t.Error("revoked session still valid")
	}
	tok, _ = s.Mint("127.0.0.1:5000")
	sid, _ = s.Exchange(tok, "127.0.0.1:5000")
	now = now.Add(16 * time.Minute)
	if s.Valid(sid, "127.0.0.1:5000") {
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
	go func() { _ = ServeLaunch(ctx, ln, s) }()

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
	sid, ok := s.Exchange(tok, "127.0.0.1:7000")
	if !ok {
		t.Fatalf("exchange failed for %q", line)
	}
	_ = conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	for s.Valid(sid, "127.0.0.1:7000") {
		if time.Now().After(deadline) {
			t.Fatal("session not revoked after launch disconnect")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
