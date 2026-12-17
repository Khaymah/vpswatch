package update

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestState_RoundTripsAndReplacesASymlinkInsteadOfFollowingIt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "update.json")
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(victim, path); err != nil {
			t.Fatal(err)
		}
	}
	want := State{CheckedAt: time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC), Current: "v0.5.0-rc.8", Latest: "v0.5.0-rc.9", Channel: "rc"}
	if err := WriteState(path, want, 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := ReadState(path)
	if !ok || got != want {
		t.Fatalf("got %+v %v", got, ok)
	}
	if b, _ := os.ReadFile(victim); string(b) != "keep" {
		t.Errorf("the symlink target was overwritten: %q", b)
	}
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink != 0 || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o644) {
		t.Errorf("mode %v %v", fi.Mode(), err)
	}
	if _, ok := ReadState(filepath.Join(dir, "missing.json")); ok {
		t.Error("a missing file read as ok")
	}
}
