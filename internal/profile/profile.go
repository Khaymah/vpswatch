package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	nameRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	hostRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$|^\[[0-9A-Fa-f:]+\]$|^[0-9A-Fa-f:]+$`)
	currencyRe = regexp.MustCompile(`^[A-Za-z]{2,5}$`)
	userRe     = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}$`)
	ErrNoSuc   = errors.New("profile: no such server")
)

type Server struct {
	Name  string `json:"name"`
	Host  string `json:"host"`
	User  string `json:"user"`
	Port  int    `json:"port,omitempty"`
	Stdio bool   `json:"stdio,omitempty"`

	MonthlyCost float64 `json:"monthly_cost,omitempty"`
	Currency    string  `json:"currency,omitempty"`
}

func (s Server) Target() string { return s.User + "@" + s.Host }

func (s Server) SSHArgs() []string {
	if s.Port != 0 && s.Port != 22 {
		return []string{"-p", strconv.Itoa(s.Port)}
	}
	return nil
}

func (s Server) Validate() error {
	switch {
	case !nameRe.MatchString(s.Name):
		return fmt.Errorf("profile: name %q must be letters, digits, dot, dash or underscore", s.Name)
	case !hostRe.MatchString(s.Host):
		return fmt.Errorf("profile: %q is not a host name or IP address", s.Host)
	case !userRe.MatchString(s.User):
		return fmt.Errorf("profile: %q is not a valid user name", s.User)
	case s.Port < 0 || s.Port > 65535:
		return fmt.Errorf("profile: port %d is out of range", s.Port)
	case s.MonthlyCost < 0 || s.MonthlyCost > 1e9:
		return fmt.Errorf("profile: monthly cost %v is out of range", s.MonthlyCost)
	case s.Currency != "" && !currencyRe.MatchString(s.Currency):
		return fmt.Errorf("profile: currency %q must be 2 to 5 letters", s.Currency)
	}
	return nil
}

type Book struct {
	Default    string   `json:"default"`
	Servers    []Server `json:"servers"`
	AutoUpdate *bool    `json:"auto_update,omitempty"`
}

func (b Book) AutoUpdateOn() bool { return b.AutoUpdate == nil || *b.AutoUpdate }

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("profile: config dir: %w", err)
	}
	return filepath.Join(dir, "vpswatch", "servers.json"), nil
}

func Load(path string) (Book, error) {
	var b Book
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return b, fmt.Errorf("profile: read %s: %w", path, err)
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		return b, fmt.Errorf("profile: parse %s: %w", path, err)
	}
	for _, s := range b.Servers {
		if err := s.Validate(); err != nil {
			return Book{}, fmt.Errorf("profile: %s has a bad entry, fix or delete the file: %w", path, err)
		}
	}
	return b, nil
}

func (b Book) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("profile: %w", err)
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("profile: write: %w", err)
	}
	return os.Rename(tmp, path)
}

func (b *Book) Put(s Server) error {
	if err := s.Validate(); err != nil {
		return err
	}
	for i := range b.Servers {
		if b.Servers[i].Name == s.Name {
			b.Servers[i] = s
			return nil
		}
	}
	b.Servers = append(b.Servers, s)
	sort.Slice(b.Servers, func(i, j int) bool { return b.Servers[i].Name < b.Servers[j].Name })
	if b.Default == "" {
		b.Default = s.Name
	}
	return nil
}

func (b *Book) Remove(name string) error {
	for i, s := range b.Servers {
		if s.Name == name {
			b.Servers = append(b.Servers[:i], b.Servers[i+1:]...)
			if b.Default == name {
				b.Default = ""
				if len(b.Servers) > 0 {
					b.Default = b.Servers[0].Name
				}
			}
			return nil
		}
	}
	return ErrNoSuc
}

func (b *Book) SetDefault(name string) error {
	if _, ok := b.Get(name); !ok {
		return ErrNoSuc
	}
	b.Default = name
	return nil
}

func (b Book) Get(name string) (Server, bool) {
	for _, s := range b.Servers {
		if s.Name == name {
			return s, true
		}
	}
	return Server{}, false
}

func (b Book) Resolve(arg string) (Server, bool) {
	if arg == "" {
		return b.Get(b.Default)
	}
	if strings.ContainsAny(arg, "@") {
		return Server{}, false
	}
	return b.Get(arg)
}

func NameFor(host string) string {
	name := strings.Trim(host, "[]")
	name = strings.NewReplacer(":", "-", "/", "-").Replace(name)
	if i := strings.IndexByte(name, '.'); i > 0 && !isIP(name) {
		name = name[:i]
	}
	if !nameRe.MatchString(name) {
		return "server"
	}
	return name
}

func isIP(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && c != '.' {
			return false
		}
	}
	return true
}
