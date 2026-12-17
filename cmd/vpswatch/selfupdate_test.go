package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/update"
)

func TestCLIUpdateBlocked_WindowsOnlyUnderLocalAppData(t *testing.T) {
	local := filepath.Join("C", "Users", "sab", "AppData", "Local")
	for exe, want := range map[string]string{
		filepath.Join(local, "vpswatch", "vpswatch.exe"):                "",
		filepath.Join("C", "Program Files", "vpswatch", "vpswatch.exe"): "outside",
		filepath.Join("C", "Users", "sab", "scoop", "vpswatch.exe"):     "outside",
	} {
		got := cliUpdateBlocked(exe, "windows", local)
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q", exe, got)
		}
	}
	if got := cliUpdateBlocked(filepath.Join(local, "vpswatch.exe"), "windows", ""); got == "" {
		t.Error("updated without LOCALAPPDATA")
	}
}

func TestCLIUpdateBlocked_UnixNeedsAUserOwnedPrivateDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix ownership")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "vpswatch")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := cliUpdateBlocked(exe, runtime.GOOS, ""); got != "" {
		t.Fatalf("own binary blocked: %q", got)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if got := cliUpdateBlocked(exe, runtime.GOOS, ""); !strings.Contains(got, "writable") {
		t.Errorf("world-writable dir: %q", got)
	}
	for _, p := range []string{"/usr/bin/vpswatch", "/opt/homebrew/bin/vpswatch", "/nix/store/x/bin/vpswatch"} {
		if got := cliUpdateBlocked(p, "linux", ""); !strings.Contains(got, "package manager") {
			t.Errorf("%s: %q", p, got)
		}
	}
	if os.Getuid() != 0 {
		if got := cliUpdateBlocked("/bin/sh", "linux", ""); !strings.Contains(got, "not owned by you") {
			t.Errorf("root-owned binary: %q", got)
		}
	}
}

func TestCLIUpdateState_RoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vpswatch", "update.json")
	if st := loadCLIState(path); !st.CheckedAt.IsZero() {
		t.Fatalf("missing file gave %+v", st)
	}
	at := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
	want := update.State{CheckedAt: at, Latest: "v0.5.0-rc.7", Error: "boom"}
	if err := saveCLIState(path, want); err != nil {
		t.Fatal(err)
	}
	if got := loadCLIState(path); got != want {
		t.Errorf("got %+v", got)
	}
}
