package applog

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	tailBytes  = 256 << 10
	maxLine    = 4 << 10
	maxMessage = 160
	minRepeat  = 2
	topGroups  = 5
	maxGroups  = 500

	maxKeptPaths = 8
)

var (
	ansiRe     = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	stampRe    = regexp.MustCompile(`^\s*(\[[^\]]{0,40}\]|\d{4}[-/]\d{2}[-/]\d{2}[T ]\d{2}:\d{2}:\d{2}[.,0-9]*(Z|[+-]\d{2}:?\d{2})?|\d{2}:\d{2}:\d{2}[.,0-9]*)[\s:|-]*`)
	emailRe    = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	urlRe      = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]{1,20}://[^\s"'<>]+`)
	secretRe   = regexp.MustCompile(`(?i)(pass(word|wd)?|pwd|secret|token|api[_-]?key|access[_-]?key|authorization|bearer|cookie|credential|session[_-]?id)("|')?\s{0,2}[:=]?\s{0,2}("|')?[^\s"',;&]+`)
	bearerRe   = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]+`)
	awsKeyRe   = regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)
	jwtRe      = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}(\.[A-Za-z0-9_-]*)?`)
	homeRe     = regexp.MustCompile(`/(home|Users)/[^/\s"':]+`)
	ipRe       = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b|(?i)\b[0-9a-f]{1,4}(:[0-9a-f]{0,4}){2,7}\b|::[0-9a-f]{1,4}\b`)
	sqlRe      = regexp.MustCompile(`(?i)\(SQL: .*$`)
	codePathRe = regexp.MustCompile(`(/[A-Za-z0-9_.@-]{1,40}){2,12}\.(php|js|mjs|cjs|ts|tsx|jsx|vue|py|rb|go|java|json|html|twig|sql|sh)\b`)
	quotedRe   = regexp.MustCompile(`"[^"]*"|'[^']*'|` + "`[^`]*`")
	tokenRe    = regexp.MustCompile(`\b[A-Za-z0-9_+/=-]{16,}\b`)
	hexRe      = regexp.MustCompile(`\b(0x)?[0-9A-Fa-f]{8,}\b`)
	numberRe   = regexp.MustCompile(`\d+`)
	spaceRe    = regexp.MustCompile(`\s+`)
	errorWords = []string{"error", "exception", "fatal", "fail", "panic", "econn", "etimedout", "enotfound", "eaddrinuse", "unhandled", "rejected", "denied", "refused", "timeout", "killed", "segfault", "out of memory", "cannot", "undefined", "warning"}
)

func Redact(line string) string {
	s := ansiRe.ReplaceAllString(line, "")
	s = model.PlainText(strings.ReplaceAll(s, "\t", " "), maxLine)
	s = jwtRe.ReplaceAllString(s, "<token>")
	s = awsKeyRe.ReplaceAllString(s, "<token>")
	s = bearerRe.ReplaceAllString(s, "$1 <secret>")
	s = secretRe.ReplaceAllString(s, "$1=<secret>")
	s = emailRe.ReplaceAllString(s, "<email>")
	return strings.TrimSpace(s)
}

func Mask(line string) string {
	s := ansiRe.ReplaceAllString(line, "")
	s = model.PlainText(strings.ReplaceAll(s, "\t", " "), maxLine)
	for i := 0; i < 3; i++ {
		next := stampRe.ReplaceAllString(s, "")
		if next == s {
			break
		}
		s = next
	}
	s = sqlRe.ReplaceAllString(s, "(SQL: …)")
	s = urlRe.ReplaceAllString(s, "<url>")
	s = jwtRe.ReplaceAllString(s, "<token>")
	s = awsKeyRe.ReplaceAllString(s, "<token>")
	s = bearerRe.ReplaceAllString(s, "$1 <secret>")
	s = secretRe.ReplaceAllString(s, "$1=<secret>")
	s = emailRe.ReplaceAllString(s, "<email>")
	s = homeRe.ReplaceAllString(s, "/$1/<user>")
	var kept []string
	s = codePathRe.ReplaceAllStringFunc(s, func(p string) string {
		if len(kept) == maxKeptPaths {
			return p
		}
		kept = append(kept, cleanCodePath(p))
		return "\x01" + string(rune('a'+len(kept)-1)) + "\x02"
	})
	s = quotedRe.ReplaceAllString(s, `"…"`)
	s = ipRe.ReplaceAllString(s, "<ip>")
	s = tokenRe.ReplaceAllStringFunc(s, func(tok string) string {
		if strings.ContainsAny(tok, "0123456789+/=") {
			return "<token>"
		}
		return tok
	})
	s = hexRe.ReplaceAllString(s, "<hex>")
	s = numberRe.ReplaceAllString(s, "N")
	for i, p := range kept {
		s = strings.ReplaceAll(s, "\x01"+string(rune('a'+i))+"\x02", p)
	}
	s = strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
	return model.PlainText(s, maxMessage)
}

var (
	userContentDirs = map[string]bool{"uploads": true, "upload": true, "storage": true, "files": true, "media": true, "tmp": true, "temp": true, "cache": true, "sessions": true, "attachments": true, "documents": true, "users": true, "user": true, "avatars": true, "private": true}
	siteLogRoots    = []string{"/var/log/nginx/", "/www/wwwlogs/"}
	sharedLogNames  = map[string]bool{"error.log": true, "nginx_error.log": true, "access.log": true}
)

func cleanCodePath(p string) string {
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		switch {
		case userContentDirs[strings.ToLower(seg)] && i < len(segs)-1:
			return strings.Join(segs[:i+1], "/") + "/…"
		case ipRe.MatchString(seg):
			segs[i] = "<ip>"
		case len(seg) >= 16 && strings.ContainsAny(seg, "0123456789"):
			segs[i] = "<token>"
		}
	}
	return strings.Join(segs, "/")
}

func SiteLogPath(p string) bool {
	if !strings.HasSuffix(p, ".log") || strings.Contains(p, "/../") || sharedLogNames[p[strings.LastIndexByte(p, '/')+1:]] {
		return false
	}
	for _, root := range siteLogRoots {
		if strings.HasPrefix(p, root) && !strings.Contains(p[len(root):], "/") {
			return true
		}
	}
	return false
}

func looksLikeError(masked string) bool {
	low := strings.ToLower(masked)
	if strings.HasPrefix(low, "at ") || len(low) < 8 {
		return false
	}
	for _, w := range errorWords {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

type prepared struct {
	message string
	at      time.Time
	ok      bool
}

type prepare func(line string) prepared

func Group(r io.Reader, source string) []model.LogErrorGroup {
	groups, _ := group(r, source, nil, time.Time{})
	return groups
}

const (
	nginxStamp  = "2006/01/02 15:04:05"
	phpStderr   = `FastCGI sent in stderr: "PHP message: `
	phpStderrTo = `" while reading`
)

var nginxLevelRe = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}) \[(error|crit|alert|emerg)\] \d+#\d+: (\*\d+ )?`)

func nginxLine(line string) prepared {
	m := nginxLevelRe.FindStringSubmatch(line)
	if m == nil {
		return prepared{}
	}
	msg := line[len(m[0]):]
	if i := strings.Index(msg, ", client: "); i >= 0 {
		msg = msg[:i]
	}
	if i := strings.Index(msg, phpStderr); i >= 0 {
		rest := msg[i+len(phpStderr):]
		if j := strings.LastIndex(rest, phpStderrTo); j >= 0 {
			rest = rest[:j]
		}
		msg = "PHP: " + strings.ReplaceAll(rest, `"`, "")
	}
	at, _ := time.ParseInLocation(nginxStamp, m[1], time.Local)
	return prepared{message: msg, at: at, ok: true}
}

func group(r io.Reader, source string, prep prepare, now time.Time) ([]model.LogErrorGroup, []model.HourCount) {
	counts := map[string]int{}
	last := map[string]time.Time{}
	hours := map[int64]int{}
	br := bufio.NewReaderSize(r, maxLine)
	skipping := false
	for {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			skipping = true
			continue
		}
		if len(line) > 0 && !skipping && bytes.IndexByte(line, 0) < 0 {
			text, at, keep := string(line), time.Time{}, true
			if prep != nil {
				p := prep(text)
				text, at, keep = p.message, p.at, p.ok
			}
			if m := Mask(text); keep && (prep != nil && len(m) >= 8 || looksLikeError(m)) {
				if _, known := counts[m]; known || len(counts) < maxGroups {
					counts[m]++
					if at.After(last[m]) {
						last[m] = at
					}
				}
				if !at.IsZero() && !at.After(now) && now.Sub(at) < 24*time.Hour {
					hours[at.Unix()/3600]++
				}
			}
		}
		skipping = false
		if err != nil {
			break
		}
	}
	out := []model.LogErrorGroup{}
	for msg, n := range counts {
		if n >= minRepeat {
			out = append(out, model.LogErrorGroup{Source: source, Message: msg, Count: n, LastAt: last[msg]})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Message < out[j].Message
	})
	if len(out) > topGroups {
		out = out[:topGroups]
	}
	perHour := make([]model.HourCount, 0, len(hours))
	for h, n := range hours {
		perHour = append(perHour, model.HourCount{At: time.Unix(h*3600, 0), Count: n})
	}
	sort.Slice(perHour, func(i, j int) bool { return perHour[i].At.Before(perHour[j].At) })
	return out, perHour
}

type Line struct {
	Message string
	At      time.Time
}

func GroupLines(lines []Line, source string) []model.LogErrorGroup {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(strconv.FormatInt(l.At.UnixMicro(), 10))
		b.WriteByte('\t')
		b.WriteString(strings.ReplaceAll(l.Message, "\n", " "))
		b.WriteByte('\n')
	}
	prep := func(line string) prepared {
		stamp, msg, ok := strings.Cut(strings.TrimRight(line, "\n"), "\t")
		usec, err := strconv.ParseInt(stamp, 10, 64)
		if !ok || err != nil {
			return prepared{}
		}
		return prepared{message: msg, at: time.UnixMicro(usec), ok: true}
	}
	groups, _ := group(strings.NewReader(b.String()), source, prep, time.Now())
	return groups
}
