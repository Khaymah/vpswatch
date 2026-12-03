package redact

import (
	"regexp"
	"strings"
)

const Mask = "***"

var (
	secretWord  = `(?:pass(?:word|wd)?|pwd|secret|token|api[-_]?key|apikey|access[-_]?key|private[-_]?key|auth|credentials?|key)`
	flagWithVal = regexp.MustCompile(`(?i)^(--?[a-z0-9_.-]*` + secretWord + `[a-z0-9_.-]*=)(.+)$`)
	flagAlone   = regexp.MustCompile(`(?i)^--?[a-z0-9_.-]*` + secretWord + `[a-z0-9_.-]*$`)
	envAssign   = regexp.MustCompile(`(?i)^([a-z_][a-z0-9_]*` + secretWord + `[a-z0-9_]*=)(.+)$`)
	urlCreds    = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^:/@\s]+:)([^@\s]+)(@)`)
	shortPass   = regexp.MustCompile(`^(-p)(.+)$`)
	bearer      = regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9._~+/=-]{8,}`)
)

func Cmdline(args []string) []string {
	if len(args) == 0 {
		return args
	}
	out := make([]string, len(args))
	mysqlLike := isMySQLClient(args[0])
	maskNext := false
	for i, a := range args {
		if maskNext {
			out[i] = Mask
			maskNext = false
			continue
		}
		out[i], maskNext = arg(a, i == 0, mysqlLike)
	}
	return out
}

func arg(a string, isProgram, mysqlLike bool) (string, bool) {
	if !isProgram {
		if m := flagWithVal.FindStringSubmatch(a); m != nil {
			return m[1] + Mask, false
		}
		if flagAlone.MatchString(a) && !strings.Contains(a, "=") {
			return a, true
		}
		if m := shortPass.FindStringSubmatch(a); m != nil && mysqlLike {
			return m[1] + Mask, false
		}
	}
	return String(a), false
}

func String(s string) string {
	if m := envAssign.FindStringSubmatch(s); m != nil {
		return m[1] + Mask
	}
	s = urlCreds.ReplaceAllString(s, "${1}"+Mask+"${3}")
	return bearer.ReplaceAllString(s, "${1}"+Mask)
}

func Env(vars []string) []string {
	out := make([]string, len(vars))
	for i, v := range vars {
		out[i] = String(v)
	}
	return out
}

func isMySQLClient(program string) bool {
	base := program[strings.LastIndexByte(program, '/')+1:]
	return strings.HasPrefix(base, "mysql") || strings.HasPrefix(base, "mariadb")
}
