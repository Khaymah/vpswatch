//go:build !windows

package act

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"gopkg.in/yaml.v3"
)

const (
	DefaultPath = "/etc/vpswatch/actions.yaml"
	NginxConf   = "/etc/nginx/nginx.conf"
	maxFile     = 64 << 10
	maxActions  = 50
)

type Verb string

const (
	PM2Restart  Verb = "pm2_restart"
	UnitRestart Verb = "unit_restart"
	NginxReload Verb = "nginx_reload"
)

type Action struct {
	ID     string `yaml:"id" json:"id"`
	Verb   Verb   `yaml:"verb" json:"verb"`
	Target string `yaml:"target,omitempty" json:"target,omitempty"`
	User   string `yaml:"user,omitempty" json:"user,omitempty"`
	PM2Bin string `yaml:"pm2_bin,omitempty" json:"pm2_bin,omitempty"`
	Conf   string `yaml:"conf,omitempty" json:"conf,omitempty"`
}

func (a Action) NginxConfPath() string {
	if a.Conf != "" {
		return a.Conf
	}
	return NginxConf
}

type Allowlist struct {
	AllowWithListener bool     `yaml:"allow_with_listener"`
	Actions           []Action `yaml:"actions"`
}

var (
	ErrMissing = errors.New("act: no allowlist file")

	idRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	pm2NameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@-]{0,63}$`)
	digitsRe  = regexp.MustCompile(`^[0-9]+$`)
	userRe    = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	unitRe    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:-]{0,110}\.service$`)
	binRe     = regexp.MustCompile(`^/[A-Za-z0-9_./@+-]{1,250}$`)

	deniedUnits = []string{"vpswatch", "sshd", "ssh.", "ssh@", "systemd-", "dbus", "getty", "serial-getty", "user@", "init."}
)

func (l Allowlist) Find(id string) (Action, bool) {
	for _, a := range l.Actions {
		if a.ID == id {
			return a, true
		}
	}
	return Action{}, false
}

func Parse(b []byte) (Allowlist, error) {
	if len(b) > maxFile {
		return Allowlist{}, fmt.Errorf("act: allowlist is larger than %d bytes", maxFile)
	}
	var l Allowlist
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&l); err != nil && !errors.Is(err, io.EOF) {
		return Allowlist{}, fmt.Errorf("act: allowlist: %w", err)
	}
	if len(l.Actions) > maxActions {
		return Allowlist{}, fmt.Errorf("act: at most %d actions", maxActions)
	}
	seenID := map[string]bool{}
	seenRule := map[string]bool{}
	for _, a := range l.Actions {
		if err := a.Validate(); err != nil {
			return Allowlist{}, err
		}
		rule := string(a.Verb) + "\x00" + a.Target + "\x00" + a.User
		if seenID[a.ID] || seenRule[rule] {
			return Allowlist{}, fmt.Errorf("act: action %q is listed twice", a.ID)
		}
		seenID[a.ID], seenRule[rule] = true, true
	}
	return l, nil
}

func (a Action) Validate() error {
	if !idRe.MatchString(a.ID) {
		return fmt.Errorf("act: bad action id %q", a.ID)
	}
	bad := func(why string) error { return fmt.Errorf("act: action %q: %s", a.ID, why) }
	switch a.Verb {
	case PM2Restart:
		if !pm2NameRe.MatchString(a.Target) || digitsRe.MatchString(a.Target) || strings.EqualFold(a.Target, "all") {
			return bad("target must be one pm2 app name (not all, not a number)")
		}
		if !userRe.MatchString(a.User) || a.User == "root" {
			return bad("user must be the account that owns the pm2 daemon, not root")
		}
		if !binRe.MatchString(a.PM2Bin) || filepath.Clean(a.PM2Bin) != a.PM2Bin || filepath.Base(a.PM2Bin) != "pm2" {
			return bad("pm2_bin must be the absolute path of pm2")
		}
		if a.Conf != "" {
			return bad("conf is only for nginx_reload")
		}
	case UnitRestart:
		if !unitRe.MatchString(a.Target) || strings.Contains(a.Target, "@") {
			return bad("target must be a plain .service name")
		}
		for _, p := range deniedUnits {
			if strings.HasPrefix(a.Target, p) {
				return bad("this service cannot be restarted from vpswatch")
			}
		}
		if a.User != "" || a.PM2Bin != "" {
			return bad("user and pm2_bin are only for pm2_restart")
		}
		if a.Conf != "" {
			return bad("conf is only for nginx_reload")
		}
	case NginxReload:
		if a.Target != "" || a.User != "" || a.PM2Bin != "" {
			return bad("nginx_reload takes no target")
		}
		if a.Conf != "" && (!binRe.MatchString(a.Conf) || filepath.Clean(a.Conf) != a.Conf || !strings.HasSuffix(a.Conf, ".conf")) {
			return bad("conf must be the absolute path of nginx.conf")
		}
	default:
		return bad("verb must be pm2_restart, unit_restart or nginx_reload")
	}
	return nil
}

func (a Action) Steps() [][]string {
	switch a.Verb {
	case PM2Restart:
		return [][]string{{a.PM2Bin, "restart", a.Target}}
	case UnitRestart:
		return [][]string{{"systemctl", "--no-ask-password", "restart", "--", a.Target}}
	case NginxReload:
		return [][]string{{"nginx", "-t", "-c", a.NginxConfPath()}, {"systemctl", "--no-ask-password", "reload", "--", "nginx.service"}}
	}
	return nil
}

func (a Action) Hash() string {
	b, _ := json.Marshal(struct {
		ID    string     `json:"id"`
		User  string     `json:"user"`
		Steps [][]string `json:"steps"`
	}{a.ID, a.User, a.Steps()})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func Load(path string) (Allowlist, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return Allowlist{}, ErrMissing
	}
	if err != nil {
		return Allowlist{}, fmt.Errorf("act: open allowlist: %w", err)
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return Allowlist{}, fmt.Errorf("act: stat allowlist: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return Allowlist{}, errors.New("act: allowlist is not a regular file")
	}
	if err := RootOwned(fi); err != nil {
		return Allowlist{}, fmt.Errorf("act: %s %w", path, err)
	}
	if err := RootOwnedPath(filepath.Dir(path)); err != nil {
		return Allowlist{}, err
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return Allowlist{}, fmt.Errorf("act: read allowlist: %w", err)
	}
	return Parse(b)
}

func RootOwned(fi fs.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("cannot be checked for ownership")
	}
	if st.Uid != 0 {
		return errors.New("is not owned by root")
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return errors.New("is writable by group or others")
	}
	return nil
}

func RootOwnedPath(dir string) error {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("act: resolve %w", err)
	}
	for {
		fi, err := os.Lstat(dir)
		if err != nil {
			return fmt.Errorf("act: stat %s: %w", dir, err)
		}
		if err := RootOwned(fi); err != nil {
			return fmt.Errorf("act: %s %w", dir, err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}
