package accesslog

import (
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const timeLayout = "02/Jan/2006:15:04:05 -0700"

type Hit struct {
	At     time.Time
	Path   string
	Status int
	Bot    bool
	Millis int
	Timed  bool
}

var botMarks = []string{"bot", "crawl", "spider", "slurp", "monitor", "uptime", "curl/", "wget/", "python-requests", "go-http-client", "scan", "zgrab", "masscan", "headless"}

func isBot(ua string) bool {
	if ua == "" || ua == "-" {
		return true
	}
	ua = strings.ToLower(ua)
	for _, m := range botMarks {
		if strings.Contains(ua, m) {
			return true
		}
	}
	return false
}

const maxPath = 120

func cleanPath(p string) string {
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	segs := strings.Split(model.PlainText(p, maxPath), "/")
	for i, s := range segs {
		if looksLikeID(s) {
			segs[i] = ":id"
		}
	}
	return strings.Join(segs, "/")
}

func looksLikeID(s string) bool {
	if len(s) == 0 {
		return false
	}
	digits, upper, hyphen := 0, 0, false
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c >= 'A' && c <= 'Z':
			upper++
		case c == '-':
			hyphen = true
		case (c >= 'a' && c <= 'z') || c == '_' || c == '=' || c == '.' || c == '~':
		default:
			return false
		}
	}
	switch {
	case digits == len(s):
		return true
	case len(s) < 16:
		return false
	case digits*3 >= len(s), digits > 0 && upper > 0:
		return true
	}
	return len(s) >= 32 && !hyphen
}

func ParseLine(line string) (Hit, bool) {
	var h Hit
	q1 := strings.IndexByte(line, '"')
	if q1 < 0 {
		return h, false
	}
	head := strings.TrimRight(line[:q1], " ")
	lb := strings.LastIndexByte(head, '[')
	if lb < 0 || !strings.HasSuffix(head, "]") {
		return h, false
	}
	at, err := time.Parse(timeLayout, head[lb+1:len(head)-1])
	if err != nil {
		return h, false
	}
	rest := line[q1+1:]
	q2 := strings.IndexByte(rest, '"')
	if q2 < 0 {
		return h, false
	}
	req := rest[:q2]
	after := strings.TrimLeft(rest[q2+1:], " ")
	statusStr, tail, _ := strings.Cut(after, " ")
	status, err := strconv.Atoi(statusStr)
	if err != nil || status < 100 || status > 599 {
		return h, false
	}
	parts := strings.SplitN(req, " ", 3)
	path := "-"
	if len(parts) >= 2 {
		path = cleanPath(parts[1])
	}
	ua := ""
	quoted := strings.Split(tail, `"`)
	if len(quoted) >= 4 {
		ua = quoted[3]
	}
	h = Hit{At: at, Path: path, Status: status, Bot: isBot(ua)}
	for i := 4; i < len(quoted); i += 2 {
		if ms, ok := requestMillis(quoted[i]); ok {
			h.Millis, h.Timed = ms, true
			break
		}
	}
	return h, true
}

const maxRequestSeconds = 3600

func requestMillis(fields string) (int, bool) {
	for _, f := range strings.Fields(fields) {
		v, named := strings.CutPrefix(f, "rt=")
		if !named {
			v, named = strings.CutPrefix(f, "request_time=")
		}
		dot := strings.IndexByte(v, '.')
		if dot < 1 || len(v)-dot-1 != 3 || strings.ContainsAny(v, "eE+-xX") {
			if named {
				return 0, false
			}
			continue
		}
		sec, err := strconv.ParseFloat(v, 64)
		if err != nil || sec < 0 || sec > maxRequestSeconds {
			if named {
				return 0, false
			}
			continue
		}
		return int(sec*1000 + 0.5), true
	}
	return 0, false
}
