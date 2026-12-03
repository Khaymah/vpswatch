package accesslog

import (
	"strconv"
	"strings"
	"time"
)

const timeLayout = "02/Jan/2006:15:04:05 -0700"

type Hit struct {
	At     time.Time
	Path   string
	Status int
	Bot    bool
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

func cleanPath(p string) string {
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if len(p) > 120 {
		p = p[:120]
	}
	segs := strings.Split(p, "/")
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
	digits := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits == len(s) {
		return true
	}
	return len(s) >= 16 && digits*3 >= len(s)
}

func ParseLine(line string) (Hit, bool) {
	var h Hit
	lb := strings.IndexByte(line, '[')
	if lb < 0 {
		return h, false
	}
	rb := strings.IndexByte(line[lb:], ']')
	if rb < 0 {
		return h, false
	}
	at, err := time.Parse(timeLayout, line[lb+1:lb+rb])
	if err != nil {
		return h, false
	}
	rest := line[lb+rb+1:]
	q1 := strings.IndexByte(rest, '"')
	if q1 < 0 {
		return h, false
	}
	q2 := strings.IndexByte(rest[q1+1:], '"')
	if q2 < 0 {
		return h, false
	}
	req := rest[q1+1 : q1+1+q2]
	after := strings.TrimLeft(rest[q1+q2+2:], " ")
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
	if quoted := strings.Split(tail, `"`); len(quoted) >= 4 {
		ua = quoted[3]
	}
	return Hit{At: at, Path: path, Status: status, Bot: isBot(ua)}, true
}
