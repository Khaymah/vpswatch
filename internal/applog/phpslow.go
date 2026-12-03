package applog

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	phpSlowStamp   = "02-Jan-2006 15:04:05"
	phpSlowTail    = 512 << 10
	phpSlowTop     = 5
	phpSlowMaxFunc = 200
	phpScriptKey   = "script_filename = "
)

var (
	phpSlowHeadRe  = regexp.MustCompile(`^\[(\d{2}-[A-Za-z]{3}-\d{4} \d{2}:\d{2}:\d{2})\]\s+\[pool [^\]]{1,64}\] pid \d+$`)
	phpSlowFrameRe = regexp.MustCompile(`^\[0x[0-9a-fA-F]+\] ([A-Za-z_\\][A-Za-z0-9_\\]{0,60}((::|->)[A-Za-z_][A-Za-z0-9_]{0,40})?\(\)) /`)
	sharedWebRoots = map[string]bool{"/www/wwwroot": true, "/var/www": true, "/home": true, "/srv": true, "/opt": true, "/usr/share/nginx": true, "/var": true, "/www": true, "/usr": true}
	PHPSlowLogs    = []string{"/www/server/php/*/var/log/slow.log", "/var/log/php-fpm/*slow.log", "/var/log/php*slow*.log"}
)

func underRoot(script string, roots []string) bool {
	if strings.Contains(script, "/../") || strings.Contains(script, "/./") {
		return false
	}
	for _, r := range roots {
		r = strings.TrimSuffix(r, "/")
		if strings.Count(r, "/") >= 2 && !sharedWebRoots[r] && strings.HasPrefix(script, r+"/") {
			return true
		}
	}
	return false
}

func ParsePHPSlow(r io.Reader, now time.Time, roots []string) model.PHPSlow {
	out := model.PHPSlow{Known: true, Top: []model.PHPSlowFunc{}}
	counts := map[string]int{}
	var at time.Time
	wantFrame := false
	br := bufio.NewReaderSize(r, maxLine)
	long := false
	for {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = true
			continue
		}
		if len(line) > 0 && !long && bytes.IndexByte(line, 0) < 0 {
			s := strings.TrimRight(string(line), "\r\n")
			switch {
			case phpSlowHeadRe.MatchString(s):
				at, _ = time.ParseInLocation(phpSlowStamp, phpSlowHeadRe.FindStringSubmatch(s)[1], time.Local)
				wantFrame = false
			case strings.HasPrefix(s, phpScriptKey):
				wantFrame = !at.IsZero() && !at.After(now) && now.Sub(at) < 24*time.Hour && underRoot(strings.TrimPrefix(s, phpScriptKey), roots)
				if wantFrame {
					out.Count24h++
					if at.After(out.LastAt) {
						out.LastAt = at
					}
				}
			case wantFrame:
				wantFrame = false
				if m := phpSlowFrameRe.FindStringSubmatch(s); m != nil {
					if _, known := counts[m[1]]; known || len(counts) < phpSlowMaxFunc {
						counts[m[1]]++
					}
				}
			}
		}
		long = false
		if err != nil {
			break
		}
	}
	for fn, n := range counts {
		out.Top = append(out.Top, model.PHPSlowFunc{Function: fn, Count: n})
	}
	sort.Slice(out.Top, func(i, j int) bool {
		if out.Top[i].Count != out.Top[j].Count {
			return out.Top[i].Count > out.Top[j].Count
		}
		return out.Top[i].Function < out.Top[j].Function
	})
	if len(out.Top) > phpSlowTop {
		out.Top = out.Top[:phpSlowTop]
	}
	return out
}

func MergePHPSlow(a, b model.PHPSlow) model.PHPSlow {
	if !b.Known {
		return a
	}
	if !a.Known {
		return b
	}
	a.Count24h += b.Count24h
	if b.LastAt.After(a.LastAt) {
		a.LastAt = b.LastAt
	}
	byFn := map[string]int{}
	for _, f := range append(a.Top, b.Top...) {
		byFn[f.Function] += f.Count
	}
	a.Top = a.Top[:0]
	for fn, n := range byFn {
		a.Top = append(a.Top, model.PHPSlowFunc{Function: fn, Count: n})
	}
	sort.Slice(a.Top, func(i, j int) bool {
		if a.Top[i].Count != a.Top[j].Count {
			return a.Top[i].Count > a.Top[j].Count
		}
		return a.Top[i].Function < a.Top[j].Function
	})
	if len(a.Top) > phpSlowTop {
		a.Top = a.Top[:phpSlowTop]
	}
	return a
}
