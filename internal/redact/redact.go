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
	urlUserinfo = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.\-]*://[^/\s:@]*:)[^/\s@]+@`)
	knownToken  = regexp.MustCompile(`\b(ghp_|gho_|ghs_|ghu_|github_pat_|glpat-|sk-|sk_live_|rk_live_|xox[abprs]-|AKIA|ASIA)[A-Za-z0-9_\-]{8,}`)
	bearer      = regexp.MustCompile(`(?i)\b(bearer|basic)\s+\S+`)
	mysqlFamily = map[string]bool{"mysql": true, "mysqldump": true, "mysqladmin": true, "mariadb": true, "mariadb-dump": true, "mariadb-admin": true}
	userFlags   = map[string]bool{"-u": true, "--user": true}
	headerFlags = map[string]bool{"-H": true, "--header": true}
)

func Cmdline(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, len(args))
	mysql := mysqlFamily[filepath.Base(args[0])]
	curl := filepath.Base(args[0]) == "curl"
	maskNext := false
	for i, a := range args {
		if maskNext {
			out[i], maskNext = Mask, false
			continue
		}
		out[i], maskNext = arg(a, mysql, curl)
	}
	return out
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

func arg(a string, mysql, curl bool) (string, bool) {
	switch {
	case mysql && strings.HasPrefix(a, "-p") && len(a) > 2:
		return "-p" + Mask, false
	case curl && userFlags[a]:
		return a, true
	case curl && headerFlags[a]:
		return a, false
	case strings.HasPrefix(a, "-") && !strings.Contains(a, "="):
		return a, isSecretFlag(a)
	case strings.HasPrefix(a, "-"):
		name, _, _ := strings.Cut(a, "=")
		if isSecretFlag(name) {
			return name + "=" + Mask, false
		}
	}
	return text(pair(a)), false
}

func isSecretFlag(flag string) bool {
	name := strings.TrimLeft(flag, "-")
	return len(name) > 1 && isSecretName(name)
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
	return bearer.ReplaceAllStringFunc(s, func(m string) string {
		scheme, _, _ := strings.Cut(m, " ")
		return scheme + " " + Mask
	})
}

func isSecretName(name string) bool {
	return secretName.MatchString(name) || keySuffix.MatchString(name)
}
