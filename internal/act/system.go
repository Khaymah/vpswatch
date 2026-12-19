//go:build linux

package act

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	systemPath   = "/usr/sbin:/usr/bin:/sbin:/bin"
	maxNginxFile = 1 << 20
	maxNginxTree = 500
)

const (
	minPM2UID   = 1000
	maxRunBytes = 64 << 10
)

var nginxRefRe = regexp.MustCompile(`(?:^|[;{}\s])(include|load_module)\s+([^;]+);`)

func SystemCheck(ctx context.Context, a Action) (*Account, error) {
	switch a.Verb {
	case UnitRestart:
		return nil, checkUnit(ctx, a.Target)
	case NginxReload:
		return nil, NginxTree(a.NginxConfPath())
	case PM2Restart:
		return checkPM2(a)
	}
	return nil, errors.New("act: unknown verb")
}

func checkUnit(ctx context.Context, unit string) error {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "systemctl", "--no-ask-password", "show", "-p", "LoadState", "-p", "Id", "--", unit)
	cmd.Env = []string{"PATH=" + systemPath, "LANG=C"}
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("act: systemctl show %s: %w", unit, err)
	}
	props := map[string]string{}
	for _, l := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			props[k] = v
		}
	}
	if props["LoadState"] != "loaded" {
		return fmt.Errorf("act: %s is not a loaded service", unit)
	}
	if props["Id"] != unit {
		return fmt.Errorf("act: %s is an alias of %s; list the real name", unit, props["Id"])
	}
	return nil
}

func checkPM2(a Action) (*Account, error) {
	u, err := user.Lookup(a.User)
	if err != nil {
		return nil, fmt.Errorf("act: user %s: %w", a.User, err)
	}
	uid, err1 := strconv.ParseUint(u.Uid, 10, 32)
	gid, err2 := strconv.ParseUint(u.Gid, 10, 32)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("act: user %s has no numeric ids", a.User)
	}
	if uid == 0 || gid == 0 {
		return nil, fmt.Errorf("act: %s is a root account", a.User)
	}
	if uid < minPM2UID || uid == 65534 {
		return nil, fmt.Errorf("act: %s is a system account; pm2 must run as a normal user", a.User)
	}
	acct := &Account{UID: uint32(uid), GID: uint32(gid), Home: filepath.Clean(u.HomeDir), Name: u.Username}
	if !filepath.IsAbs(acct.Home) || acct.Home == "/" {
		return nil, fmt.Errorf("act: user %s has no home directory", a.User)
	}
	gids, err := u.GroupIds()
	if err != nil {
		return nil, fmt.Errorf("act: groups of %s: %w", a.User, err)
	}
	for _, g := range gids {
		n, err := strconv.ParseUint(g, 10, 32)
		if err != nil || n == 0 {
			continue
		}
		acct.Groups = append(acct.Groups, uint32(n))
	}
	fi, err := os.Stat(a.PM2Bin)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("act: %s is not a file", a.PM2Bin)
	}
	sock, err := os.Lstat(filepath.Join(acct.Home, ".pm2", "rpc.sock"))
	if err != nil || sock.Mode()&fs.ModeSocket == 0 {
		return nil, fmt.Errorf("act: the pm2 daemon of %s is not running; start it as %s first", a.User, a.User)
	}
	if st, ok := sock.Sys().(*syscall.Stat_t); !ok || st.Uid != acct.UID {
		return nil, fmt.Errorf("act: the pm2 daemon socket is not owned by %s", a.User)
	}
	return acct, nil
}

func NginxTree(root string) error {
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("act: nginx: %s does not exist; set conf in actions.yaml to the path of nginx.conf", root)
	}
	queue := []string{root}
	seen := map[string]bool{}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			return fmt.Errorf("act: nginx: %w", err)
		}
		if seen[real] {
			continue
		}
		seen[real] = true
		if len(seen) > maxNginxTree {
			return fmt.Errorf("act: nginx: more than %d config files", maxNginxTree)
		}
		fi, err := os.Stat(real)
		if err != nil {
			return fmt.Errorf("act: nginx: %w", err)
		}
		if err := RootOwned(fi); err != nil {
			return fmt.Errorf("act: nginx: %s %w", real, err)
		}
		if err := RootOwnedPath(filepath.Dir(real)); err != nil {
			return fmt.Errorf("act: nginx: %w", err)
		}
		if !fi.Mode().IsRegular() || strings.HasSuffix(real, ".so") {
			continue
		}
		b, err := os.ReadFile(real)
		if err != nil {
			return fmt.Errorf("act: nginx: %w", err)
		}
		if len(b) > maxNginxFile {
			return fmt.Errorf("act: nginx: %s is too large to check", real)
		}
		for _, ref := range nginxRefs(b) {
			bases := []string{""}
			if !filepath.IsAbs(ref) {
				bases = []string{filepath.Dir(root), filepath.Dir(filepath.Dir(root)), "/usr/share/nginx", "/usr/lib/nginx", "/etc/nginx"}
			}
			for _, base := range bases {
				pat := filepath.Join(base, ref)
				if err := RootOwnedPath(nearestDir(pat)); err != nil {
					return fmt.Errorf("act: nginx: %w", err)
				}
				matches, err := filepath.Glob(pat)
				if err != nil {
					return fmt.Errorf("act: nginx: bad include %q", pat)
				}
				queue = append(queue, matches...)
			}
		}
	}
	return nil
}

func nearestDir(pattern string) string {
	if i := strings.IndexAny(pattern, "*?[\\"); i >= 0 {
		pattern = pattern[:i]
	}
	dir := filepath.Dir(pattern)
	for dir != "/" {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return dir
}

func nginxRefs(b []byte) []string {
	var clean bytes.Buffer
	for _, l := range bytes.Split(b, []byte("\n")) {
		if i := bytes.IndexByte(l, '#'); i >= 0 {
			l = l[:i]
		}
		clean.Write(l)
		clean.WriteByte('\n')
	}
	var out []string
	for _, m := range nginxRefRe.FindAllSubmatch(clean.Bytes(), -1) {
		v := strings.Trim(strings.TrimSpace(string(m[2])), `"'`)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func SystemRun(ctx context.Context, st Step) (int, []byte, error) {
	if len(st.Argv) == 0 {
		return -1, nil, errors.New("act: empty command")
	}
	env := []string{"PATH=" + systemPath, "LANG=C"}
	bin := st.Argv[0]
	if !filepath.IsAbs(bin) {
		p, err := lookSystem(bin)
		if err != nil {
			return -1, nil, err
		}
		bin = p
	}
	cmd := exec.CommandContext(ctx, bin, st.Argv[1:]...)
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if st.As != nil {
		cmd.Dir = st.As.Home
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: st.As.UID, Gid: st.As.GID, Groups: st.As.Groups}
		env = []string{
			"PATH=" + filepath.Dir(bin) + ":/usr/local/bin:/usr/bin:/bin",
			"HOME=" + st.As.Home,
			"USER=" + st.As.Name,
			"LOGNAME=" + st.As.Name,
			"PM2_HOME=" + filepath.Join(st.As.Home, ".pm2"),
			"LANG=C",
		}
	}
	cmd.Env = env
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	out := &tailBuffer{max: maxRunBytes}
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), out.Bytes(), nil
	}
	if err != nil {
		return -1, out.Bytes(), fmt.Errorf("act: %s: %w", filepath.Base(bin), err)
	}
	return 0, out.Bytes(), nil
}

func lookSystem(name string) (string, error) {
	for _, dir := range strings.Split(systemPath, ":") {
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("act: %s is not installed", name)
}

type tailBuffer struct {
	max int
	b   []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) >= t.max {
		t.b = append(t.b[:0], p[len(p)-t.max:]...)
		return n, nil
	}
	if over := len(t.b) + len(p) - t.max; over > 0 {
		t.b = append(t.b[:0], t.b[over:]...)
	}
	t.b = append(t.b, p...)
	return n, nil
}

func (t *tailBuffer) Bytes() []byte { return t.b }
