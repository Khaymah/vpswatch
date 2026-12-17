package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/update"
)

func cmdUpdate(ctx context.Context, args []string) error {
	if !serverUpdate() {
		return cmdUpdateCLI(ctx, args, os.Stdout)
	}
	var apply bool
	cfg, err := parseWithConfig("update", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&apply, "apply", false, "install the update and restart vpswatch (root; run by vpswatch-update.timer)")
	})
	if err != nil {
		return err
	}
	current, ok := update.ParseVersion(version)
	if !ok {
		fmt.Printf("vpswatch %s is a development build; updates are skipped\n", version)
		return nil
	}
	channel := update.ResolveChannel(cfg.Update.Channel, current)
	st := update.State{CheckedAt: time.Now().UTC(), Current: current.String(), Latest: current.String(), Channel: channel}
	defer func() { recordServerState(cfg, st) }()
	if channel == update.ChannelOff {
		fmt.Println("updates are off (update.channel: off)")
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	client := update.SafeClient(2 * time.Minute)
	releases, err := update.FetchReleases(ctx, client, update.DefaultAPI)
	if err != nil {
		fmt.Printf("could not check for updates, will try again next run: %v\n", err)
		prev, _ := update.ReadState(serverStatePath(cfg))
		st.Latest, st.Failed, st.Error = prev.Latest, prev.Failed, "could not check for updates"
		if st.Latest == "" {
			st.Latest = current.String()
		}
		return nil
	}
	rel, next, found := update.Pick(releases, current, channel)
	if found {
		st.Latest = next.String()
	}
	if !found {
		fmt.Printf("vpswatch %s is up to date on the %s channel\n", current, channel)
		return nil
	}
	if !apply {
		fmt.Printf("vpswatch %s is available on the %s channel (you have %s).\nInstall it with: sudo vpswatch update --apply\n", next, channel, current)
		return nil
	}
	if failed, _ := os.ReadFile(failedFile); strings.TrimSpace(string(failed)) == next.String() {
		st.Failed = next.String()
		fmt.Printf("not updating: %s failed its health check before; waiting for a newer release (delete %s to retry)\n", next, failedFile)
		return nil
	}
	if reason := updateBlocked(); reason != "" {
		st.Error = "this server cannot update itself: " + reason
	}
	installed, err := applyUpdate(ctx, cfg, client, rel, next)
	switch {
	case err != nil && strings.Contains(err.Error(), "rolled back"):
		st.Failed, st.Error = next.String(), "the update failed its health check and was rolled back"
		if werr := recordFailed(next.String()); werr != nil {
			slog.Warn("could not record the failed version", "err", werr)
		}
	case err != nil:
		st.Error = "the update could not be installed"
	case installed:
		st.Installed = next.String()
	}
	return err
}

func serverStatePath(cfg config.Config) string {
	if cfg.Agent.StateDir == "" {
		return ""
	}
	return filepath.Join(cfg.Agent.StateDir, "update.json")
}

func recordServerState(cfg config.Config, st update.State) {
	path := serverStatePath(cfg)
	if path == "" || os.Geteuid() != 0 {
		return
	}
	if fi, err := os.Lstat(filepath.Dir(path)); err != nil || !fi.IsDir() {
		return
	}
	if err := update.WriteState(path, st, 0o644); err != nil {
		slog.Warn("could not record the update state", "err", err)
	}
}

func applyUpdate(ctx context.Context, cfg config.Config, client *http.Client, rel update.Release, next update.Version) (bool, error) {
	if reason := updateBlocked(); reason != "" {
		fmt.Printf("not updating: %s\n", reason)
		return false, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return false, err
	}
	keys, err := update.ParseTrustedKeys(update.TrustedKeys)
	if err != nil {
		return false, err
	}
	u := update.Updater{
		Client:  client,
		BinDir:  filepath.Dir(exe),
		Arch:    runtime.GOARCH,
		Trusted: keys,
		Restart: restartServices,
		Healthy: func(ctx context.Context, want string) error { return waitHealthy(ctx, cfg, want) },
		Log:     func(msg string) { slog.Info(msg) },
	}
	slog.Info("updating vpswatch", "from", version, "to", next.String())
	if err := u.Apply(ctx, rel, next); err != nil {
		return false, err
	}
	slog.Info("vpswatch updated", "version", next.String())
	return true, nil
}

const failedFile = "/var/lib/vpswatch-update/failed"

func recordFailed(v string) error {
	if err := os.MkdirAll(filepath.Dir(failedFile), 0o700); err != nil {
		return err
	}
	return os.WriteFile(failedFile, []byte(v+"\n"), 0o600)
}

func updateBlocked() string {
	switch {
	case runtime.GOOS != "linux":
		return "auto-update runs on the Linux server only"
	case os.Geteuid() != 0:
		return "run as root (the vpswatch-update timer does)"
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "running in a container; pull the new image instead"
	}
	exe, err := os.Executable()
	if err != nil {
		return "cannot locate the running binary"
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "cannot resolve the running binary"
	}
	if strings.HasPrefix(exe, "/usr/bin/") {
		return "installed by a package manager; upgrade with apt or dnf"
	}
	for _, p := range []string{exe, filepath.Dir(exe)} {
		if reason := rootOnly(p); reason != "" {
			return reason
		}
	}
	return ""
}

func rootOnly(p string) string {
	fi, err := os.Stat(p)
	if err != nil {
		return "cannot stat " + p
	}
	if !ownedByRoot(fi) {
		return p + " is not owned by root"
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return p + " is writable by group or others"
	}
	return ""
}

func findTool(name string) string {
	for _, dir := range []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"} {
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return name
}

func restartServices(ctx context.Context) error {
	var cmds [][]string
	if _, err := os.Stat("/run/systemd/system"); err == nil {
		cmds = [][]string{{findTool("systemctl"), "restart", "vpswatch-agent.service", "vpswatch-web.service"}}
	} else {
		rc := findTool("rc-service")
		cmds = [][]string{{rc, "vpswatch-agent", "restart"}, {rc, "vpswatch-web", "restart"}}
	}
	for _, c := range cmds {
		cctx, cancel := context.WithTimeout(ctx, time.Minute)
		out, err := exec.CommandContext(cctx, c[0], c[1:]...).CombinedOutput()
		cancel()
		if err != nil {
			return fmt.Errorf("%s: %w: %s", strings.Join(c, " "), err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func waitHealthy(ctx context.Context, cfg config.Config, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	client := ipc.NewClient(cfg.Agent.SocketPath)
	var last error
	for {
		var st struct {
			Version string `json:"version"`
		}
		last = client.Call(ctx, ipc.MethodAgentStatus, nil, &st)
		if last == nil && st.Version != want {
			last = fmt.Errorf("agent reports %q", st.Version)
		}
		if last == nil {
			var d net.Dialer
			conn, err := d.DialContext(ctx, "unix", cfg.Web.SocketPath)
			if err == nil {
				_ = conn.Close()
				return nil
			}
			last = fmt.Errorf("web socket: %w", err)
		}
		select {
		case <-ctx.Done():
			return errors.Join(errors.New("health check timed out"), last)
		case <-time.After(2 * time.Second):
		}
	}
}
