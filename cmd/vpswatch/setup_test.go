package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Khaymah/vpswatch/internal/profile"
)

type fakeServer struct {
	keyInstalled bool
	installed    string
	calls        []string
	gotKey       string
}

func (f *fakeServer) ssh(_ context.Context, _ bool, stdin io.Reader, args ...string) (string, error) {
	cmd := args[len(args)-1]
	f.calls = append(f.calls, strings.Join(args, " "))
	switch {
	case cmd == "true":
		if !f.keyInstalled {
			return "", errors.New("permission denied")
		}
		return "", nil
	case cmd == addKeyScript:
		b, _ := io.ReadAll(stdin)
		f.gotKey, f.keyInstalled = strings.TrimSpace(string(b)), true
		return "", nil
	case strings.HasPrefix(cmd, "vpswatch version"):
		return f.installed, nil
	case strings.Contains(cmd, "install.sh"):
		f.installed = "v0.2.0\n"
		return "", nil
	}
	return "", errors.New("unexpected command: " + cmd)
}

func newWizard(t *testing.T, answers string, srv *fakeServer) (*wizard, *bytes.Buffer, string) {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "Desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	w := &wizard{in: bufio.NewReader(strings.NewReader(answers)), out: out, ssh: srv.ssh, home: home, exe: "/opt/vpswatch", goos: "linux", version: "v0.2.0",
		keygen: func(_ context.Context, path string) error {
			return os.WriteFile(path+".pub", []byte("ssh-ed25519 AAAATESTKEY vpswatch\n"), 0o644)
		}}
	return w, out, filepath.Join(home, "cfg", "servers.json")
}

func TestWizard_FirstServerEndToEnd(t *testing.T) {
	srv := &fakeServer{}
	w, out, bookPath := newWizard(t, "mail.example.com\nsab\n2222\n\n\n", srv)
	s, err := w.run(context.Background(), bookPath)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if s.Name != "mail" || s.Target() != "sab@mail.example.com" || s.Port != 2222 {
		t.Errorf("server %+v", s)
	}
	if srv.gotKey != "ssh-ed25519 AAAATESTKEY vpswatch" || srv.installed != "v0.2.0\n" {
		t.Errorf("key %q installed %q", srv.gotKey, srv.installed)
	}
	book, _ := profile.Load(bookPath)
	if book.Default != "mail" || len(book.Servers) != 1 {
		t.Errorf("book %+v", book)
	}
	shortcut, err := os.ReadFile(filepath.Join(w.home, "Desktop", "vpswatch-mail.desktop"))
	if err != nil || !strings.Contains(string(shortcut), `Exec="/opt/vpswatch" open mail`) {
		t.Errorf("shortcut %q %v", shortcut, err)
	}
	for _, c := range srv.calls {
		if !strings.Contains(c, "-p 2222") || !strings.Contains(c, "StrictHostKeyChecking=accept-new") {
			t.Errorf("ssh call without port or host key policy: %s", c)
		}
	}
}

func TestWizard_SkipsKeyAndInstallWhenReady(t *testing.T) {
	srv := &fakeServer{keyInstalled: true, installed: "v0.2.0\n"}
	w, _, bookPath := newWizard(t, "root@203.0.113.7\n\nn\nn\n", srv)
	if _, err := w.run(context.Background(), bookPath); err != nil {
		t.Fatal(err)
	}
	for _, c := range srv.calls {
		if strings.Contains(c, "install.sh") || strings.Contains(c, "authorized_keys") {
			t.Errorf("unneeded step ran: %s", c)
		}
	}
	if _, err := os.Stat(filepath.Join(w.home, "Desktop", "vpswatch-203.0.113.7.desktop")); err == nil {
		t.Error("shortcut created after answering no")
	}
}

func TestWizard_RejectsHostileAddress(t *testing.T) {
	srv := &fakeServer{}
	w, _, bookPath := newWizard(t, "host;reboot\nroot\n22\nx y\n-oProxyCommand=id\nroot\n22\nbad name\nh$(id)\nroot\n22\nstill bad!\n", srv)
	if _, err := w.run(context.Background(), bookPath); err == nil {
		t.Fatal("hostile input accepted")
	}
	if len(srv.calls) != 0 {
		t.Errorf("ssh was called with unvalidated input: %v", srv.calls)
	}
}

func TestInstallScript_PinsTheTagForReleases(t *testing.T) {
	rel := installScript("v0.2.0-rc.1")
	if !strings.Contains(rel, "/releases/download/v0.2.0-rc.1/install.sh") || !strings.Contains(rel, "--version v0.2.0-rc.1") {
		t.Errorf("release script: %s", rel)
	}
	dev := installScript("3abec3a-dirty")
	if !strings.Contains(dev, "/releases/latest/download/install.sh") || strings.Contains(dev, "--version") || strings.Contains(dev, "3abec3a") {
		t.Errorf("dev script: %s", dev)
	}
}

func TestShortcutFile_PerOS(t *testing.T) {
	p, c, _ := shortcutFile("windows", `C:\Users\sab`, `C:\vp\vpswatch.exe`, "mail")
	if !strings.HasSuffix(p, "vpswatch mail.cmd") || !strings.Contains(c, `"C:\vp\vpswatch.exe" open mail`) || !strings.Contains(c, "\r\n") {
		t.Errorf("windows %q %q", p, c)
	}
	p, c, mode := shortcutFile("darwin", "/Users/sab", "/usr/local/bin/vpswatch", "mail")
	if !strings.HasSuffix(p, "vpswatch mail.command") || !strings.HasPrefix(c, "#!/bin/sh") || mode != 0o755 {
		t.Errorf("darwin %q %q %v", p, c, mode)
	}
}
