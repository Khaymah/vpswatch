package redact

import (
	"path/filepath"
	"regexp"
	"strings"
)

const Mask = "[redacted]"

var (
	secretName  = regexp.MustCompile(`(?i)(pass|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|credential|auth|cookie|session[_-]?key|signing[_-]?key|dsn)`)
	keySuffix   = regexp.MustCompile(`(?i)(^|[_.\-])key$`)
	urlUserinfo = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.\-]*://[^/\s:@]*:)[^\s@]+@`)
	knownToken  = regexp.MustCompile(`\b(ghp_|gho_|ghs_|ghu_|github_pat_|glpat-|sk-|sk_live_|sk_test_|rk_live_|rk_test_|xox[abeprs]-|AKIA|ASIA|AIza|npm_|hf_)[A-Za-z0-9_\-]{8,}`)
	jwt         = regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]*`)
	bearer      = regexp.MustCompile(`(?i)\b(bearer|basic)\s+\S+`)
	mysqlFamily = map[string]bool{"mysql": true, "mysqldump": true, "mysqladmin": true, "mariadb": true, "mariadb-dump": true, "mariadb-admin": true}
	shortSecret = map[string]string{"curl": "-u", "sshpass": "-p", "redis-cli": "-a"}
	headerFlags = map[string]bool{"-H": true, "--header": true}
)

func Cmdline(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, len(args))
	prog := filepath.Base(args[0])
	p := program{mysql: mysqlFamily[prog], curl: prog == "curl", short: shortSecret[prog]}
	maskNext := false
	for i, a := range args {
		if maskNext && !strings.HasPrefix(a, "--") {
			out[i], maskNext = Mask, false
			continue
		}
		out[i], maskNext = arg(a, p)
	}
	return out
}

type program struct {
	mysql bool
	curl  bool
	short string
}

func Env(vars []string) []string {
	if len(vars) == 0 {
		return nil
	}
	out := make([]string, len(vars))
	for i, v := range vars {
		out[i] = text(pair(v))
	}
	return out
}

func arg(a string, p program) (string, bool) {
	switch {
	case p.mysql && strings.HasPrefix(a, "-p") && len(a) > 2:
		return "-p" + Mask, false
	case p.short != "" && a == p.short:
		return a, true
	case p.short != "" && strings.HasPrefix(a, p.short) && len(a) > len(p.short):
		return p.short + Mask, false
	case p.curl && a == "--user":
		return a, true
	case p.curl && headerFlags[a]:
		return a, false
	case strings.HasPrefix(a, "-") && !strings.Contains(a, "="):
		return a, isSecretFlag(a)
	case strings.HasPrefix(a, "-"):
		name, value, _ := strings.Cut(a, "=")
		if isSecretFlag(name) || (p.curl && name == "--user") {
			return name + "=" + Mask, false
		}
		return name + "=" + text(pair(value)), false
	}
	return text(pair(a)), false
}

func isSecretFlag(flag string) bool {
	name := strings.TrimLeft(flag, "-")
	return len(name) > 1 && !strings.HasPrefix(name, "no-") && isSecretName(name)
}

func pair(a string) string {
	for _, sep := range []string{"=", ": "} {
		key, _, ok := strings.Cut(a, sep)
		if ok && key != "" && !strings.ContainsAny(key, " /:=") && isSecretName(key) {
			return key + sep + Mask
		}
	}
	return a
}

func text(s string) string {
	s = urlUserinfo.ReplaceAllString(s, "${1}"+Mask+"@")
	s = knownToken.ReplaceAllString(s, Mask)
	s = jwt.ReplaceAllString(s, Mask)
	return bearer.ReplaceAllStringFunc(s, func(m string) string {
		scheme, _, _ := strings.Cut(m, " ")
		return scheme + " " + Mask
	})
}

func isSecretName(name string) bool {
	return secretName.MatchString(name) || keySuffix.MatchString(name)
}
