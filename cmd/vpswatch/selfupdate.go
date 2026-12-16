package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/profile"
	"github.com/Khaymah/vpswatch/internal/update"
)

const cliCheckEvery = 24 * time.Hour

type cliUpdateState struct {
	CheckedAt     time.Time `json:"checked_at"`
	Latest        string    `json:"latest,omitempty"`
	FailedVersion string    `json:"failed_version,omitempty"`
	FailedAt      time.Time `json:"failed_at,omitzero"`
	Error         string    `json:"error,omitempty"`
}

func serverUpdate() bool { return runtime.GOOS == "linux" && os.Geteuid() == 0 }

func cliStatePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "vpswatch", "update.json"), nil
}

func loadCLIState(path string) cliUpdateState {
	var st cliUpdateState
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func saveCLIState(path string, st cliUpdateState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func runningExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

var managedPrefixes = []string{"/usr/bin/", "/usr/sbin/", "/usr/local/Cellar/", "/opt/homebrew/", "/home/linuxbrew/", "/nix/", "/snap/"}

func cliUpdateBlocked(exe, goos, localAppData string) string {
	if goos == "windows" {
		if localAppData == "" {
			return "LOCALAPPDATA is not set"
		}
		rel, err := filepath.Rel(localAppData, exe)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return "installed outside %LOCALAPPDATA%; reinstall with get.ps1 to get updates"
		}
		return ""
	}
	for _, p := range managedPrefixes {
		if strings.HasPrefix(exe, p) {
			return "installed by a package manager; upgrade it there"
		}
	}
	for _, p := range []string{exe, filepath.Dir(exe)} {
		fi, err := os.Stat(p)
		if err != nil {
			return "cannot stat " + p
		}
		if !ownedByMe(fi) {
			return p + " is not owned by you (on a server, run: sudo vpswatch update --apply)"
		}
		if fi.Mode().Perm()&0o022 != 0 {
			return p + " is writable by group or others"
		}
	}
	return ""
}

func findCLIUpdate(ctx context.Context, current update.Version) (update.Release, update.Version, bool, error) {
	releases, err := update.FetchReleases(ctx, update.SafeClient(time.Minute), update.DefaultAPI)
	if err != nil {
		return update.Release{}, update.Version{}, false, err
	}
	rel, next, found := update.Pick(releases, current, update.ResolveChannel("", current))
	return rel, next, found, nil
}

func installCLIUpdate(ctx context.Context, rel update.Release, next update.Version, exe string) error {
	keys, err := update.ParseTrustedKeys(update.TrustedKeys)
	if err != nil {
		return err
	}
	u := update.Updater{Client: update.SafeClient(5 * time.Minute), Arch: runtime.GOARCH, Trusted: keys}
	return u.ApplyCLI(ctx, rel, next, runtime.GOOS, exe)
}

func cmdUpdateCLI(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	apply := fs.Bool("apply", false, "install the newer vpswatch now")
	if err := fs.Parse(args); err != nil {
		return err
	}
	current, ok := update.ParseVersion(version)
	if !ok {
		_, _ = fmt.Fprintf(out, "vpswatch %s is a development build; updates are skipped\n", version)
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	rel, next, found, err := findCLIUpdate(ctx, current)
	if err != nil {
		return fmt.Errorf("could not check for updates: %w", err)
	}
	if !found {
		_, _ = fmt.Fprintf(out, "vpswatch %s is up to date on the %s channel\n", current, current.Channel())
		return nil
	}
	if !*apply {
		_, _ = fmt.Fprintf(out, "vpswatch %s is available (you have %s). Install it with: vpswatch update --apply\n", next, current)
		return nil
	}
	exe, err := runningExe()
	if err != nil {
		return err
	}
	if reason := cliUpdateBlocked(exe, runtime.GOOS, os.Getenv("LOCALAPPDATA")); reason != "" {
		_, _ = fmt.Fprintf(out, "not updating: %s\n", reason)
		return nil
	}
	update.CleanupCLI(exe)
	if err := installCLIUpdate(ctx, rel, next, exe); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "vpswatch updated to %s (takes effect next launch)\n", next)
	return nil
}

func backgroundCLIUpdate(ctx context.Context, out io.Writer, now time.Time) {
	current, ok := update.ParseVersion(version)
	if !ok {
		return
	}
	if path, err := profile.DefaultPath(); err == nil {
		if book, err := profile.Load(path); err == nil && !book.AutoUpdateOn() {
			return
		}
	}
	exe, err := runningExe()
	if err != nil || cliUpdateBlocked(exe, runtime.GOOS, os.Getenv("LOCALAPPDATA")) != "" {
		return
	}
	update.CleanupCLI(exe)
	statePath, err := cliStatePath()
	if err != nil {
		return
	}
	st := loadCLIState(statePath)
	if now.Sub(st.CheckedAt) < cliCheckEvery {
		return
	}
	st.CheckedAt, st.Error = now, ""
	if saveCLIState(statePath, st) != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	rel, next, found, err := findCLIUpdate(ctx, current)
	if err != nil || !found {
		return
	}
	st.Latest = next.String()
	if st.FailedVersion == st.Latest && now.Sub(st.FailedAt) < cliCheckEvery {
		_ = saveCLIState(statePath, st)
		return
	}
	if err := installCLIUpdate(ctx, rel, next, exe); err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		st.FailedVersion, st.FailedAt, st.Error = st.Latest, now, err.Error()
		_ = saveCLIState(statePath, st)
		return
	}
	st.FailedVersion, st.FailedAt = "", time.Time{}
	_ = saveCLIState(statePath, st)
	_, _ = fmt.Fprintf(out, "vpswatch updated to %s (takes effect next launch)\n", next)
}
