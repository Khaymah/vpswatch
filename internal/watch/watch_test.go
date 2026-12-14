package watch

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestPending_CoalescesOpsPerPath(t *testing.T) {
	p := newPending(func() time.Time { return time.Unix(1, 0) })
	p.add("/etc/b", OpModified)
	p.add("/etc/a", OpCreated)
	p.add("/etc/a", OpModified)
	p.add("/etc/a", OpModified)
	got := p.flush()
	if len(got) != 2 || got[0].Path != "/etc/a" || len(got[0].Ops) != 2 {
		t.Fatalf("got %+v", got)
	}
	if p.flush() != nil {
		t.Error("flush did not clear")
	}
}

func TestWatcher_Run_ReportsChangesUnderRoot(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("inotify is linux only")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc", "nginx"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got := make(chan []Change, 4)
	w := Watcher{Root: root, Paths: []string{"/etc", "/missing"}, Debounce: 50 * time.Millisecond}
	go func() { _ = w.Run(ctx, func(cs []Change) { got <- cs }) }()
	time.Sleep(100 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(root, "etc", "nginx", "site.conf"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "etc", "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(root, "etc", "new", "f"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for !seen["/etc/nginx/site.conf"] || !seen["/etc/new/f"] {
		select {
		case cs := <-got:
			for _, c := range cs {
				seen[c.Path] = true
			}
		case <-ctx.Done():
			t.Fatalf("timed out, saw %v", seen)
		}
	}
}
