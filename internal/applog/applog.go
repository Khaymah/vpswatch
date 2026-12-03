package applog

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	tailBytes  = 256 << 10
	maxLine    = 4 << 10
	maxMessage = 160
	minRepeat  = 2
	topGroups  = 5
	maxGroups  = 500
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
	quotedRe   = regexp.MustCompile(`"[^"]*"|'[^']*'|` + "`[^`]*`")
	tokenRe    = regexp.MustCompile(`\b[A-Za-z0-9_+/=-]{16,}\b`)
	hexRe      = regexp.MustCompile(`\b(0x)?[0-9A-Fa-f]{8,}\b`)
	numberRe   = regexp.MustCompile(`\d+`)
	spaceRe    = regexp.MustCompile(`\s+`)
	errorWords = []string{"error", "exception", "fatal", "fail", "panic", "econn", "etimedout", "enotfound", "eaddrinuse", "unhandled", "rejected", "denied", "refused", "timeout", "killed", "segfault", "out of memory", "cannot", "undefined", "warning"}
)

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
	s = urlRe.ReplaceAllString(s, "<url>")
	s = jwtRe.ReplaceAllString(s, "<token>")
	s = awsKeyRe.ReplaceAllString(s, "<token>")
	s = bearerRe.ReplaceAllString(s, "$1 <secret>")
	s = secretRe.ReplaceAllString(s, "$1=<secret>")
	s = emailRe.ReplaceAllString(s, "<email>")
	s = homeRe.ReplaceAllString(s, "/$1/<user>")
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
	s = strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
	return model.PlainText(s, maxMessage)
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

func Group(r io.Reader, source string) []model.LogErrorGroup {
	counts := map[string]int{}
	br := bufio.NewReaderSize(r, maxLine)
	skipping := false
	for {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			skipping = true
			continue
		}
		if len(line) > 0 && !skipping && bytes.IndexByte(line, 0) < 0 {
			if m := Mask(string(line)); looksLikeError(m) {
				if _, known := counts[m]; known || len(counts) < maxGroups {
					counts[m]++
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
			out = append(out, model.LogErrorGroup{Source: source, Message: msg, Count: n})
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
	return out
}
