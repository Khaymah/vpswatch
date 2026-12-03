package files

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	slowTailBytes = 1 << 20
	slowLineBytes = 4 << 10
	slowWindow    = 24 * time.Hour
	maxSlowDBs    = 20
	maxSlowSecs   = 86400
)

var slowDBNameRe = regexp.MustCompile(`^[A-Za-z0-9_$.-]{1,64}$`)

var slowLogFixed = []string{"/var/log/mysql/mysql-slow.log", "/var/log/mysql/mariadb-slow.log", "/var/log/mysql/slow.log", "/var/log/mysql-slow.log"}

type slowEntry struct {
	db           string
	seconds      float64
	rowsExamined uint64
	at           time.Time
}

func slowField(line, key string) (string, bool) {
	i := strings.Index(line, key)
	if i < 0 {
		return "", false
	}
	f := strings.Fields(line[i+len(key):])
	if len(f) == 0 {
		return "", false
	}
	return f[0], true
}

func slowDBName(s string, known map[string]bool) string {
	name := strings.Trim(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), ";")), "`")
	if !slowDBNameRe.MatchString(name) || (known != nil && !known[name]) {
		return ""
	}
	return name
}

func slowSeconds(v string) float64 {
	sec, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(sec) || math.IsInf(sec, 0) || sec < 0 || sec > maxSlowSecs {
		return 0
	}
	return sec
}

type slowAgg struct {
	now    time.Time
	out    model.SlowQueries
	byDB   map[string]*model.SlowDatabase
	totals map[string]float64
}

func newSlowAgg(now time.Time) *slowAgg {
	return &slowAgg{now: now, out: model.SlowQueries{Known: true, Databases: []model.SlowDatabase{}}, byDB: map[string]*model.SlowDatabase{}, totals: map[string]float64{}}
}

func (a *slowAgg) add(e slowEntry) {
	if e.at.IsZero() || e.at.After(a.now) || a.now.Sub(e.at) > slowWindow {
		return
	}
	a.out.Count24h++
	if e.seconds > a.out.MaxSeconds {
		a.out.MaxSeconds = e.seconds
	}
	if e.at.After(a.out.LastAt) {
		a.out.LastAt = e.at
	}
	d, ok := a.byDB[e.db]
	if !ok {
		if len(a.byDB) >= maxSlowDBs {
			return
		}
		d = &model.SlowDatabase{Name: e.db}
		a.byDB[e.db] = d
	}
	d.Count++
	a.totals[e.db] += e.seconds
	d.MaxSeconds = max(d.MaxSeconds, e.seconds)
	d.MaxRowsExamined = max(d.MaxRowsExamined, e.rowsExamined)
}

func (a *slowAgg) result() model.SlowQueries {
	for name, d := range a.byDB {
		d.AvgSeconds = a.totals[name] / float64(d.Count)
		a.out.Databases = append(a.out.Databases, *d)
	}
	sort.Slice(a.out.Databases, func(i, j int) bool {
		if a.out.Databases[i].Count != a.out.Databases[j].Count {
			return a.out.Databases[i].Count > a.out.Databases[j].Count
		}
		return a.out.Databases[i].Name < a.out.Databases[j].Name
	})
	return a.out
}

func ParseSlowLog(r io.Reader, now time.Time, known map[string]bool) model.SlowQueries {
	agg := newSlowAgg(now)
	var cur slowEntry
	open, body, db := false, false, ""
	flush := func() {
		if open {
			agg.add(cur)
		}
		open = false
	}
	br := bufio.NewReaderSize(r, slowLineBytes)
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
			case strings.HasPrefix(s, "# Time:"), strings.HasPrefix(s, "# User@Host:"):
				flush()
				body = false
			case strings.HasPrefix(s, "# Query_time:"):
				flush()
				cur, open, body = slowEntry{db: db}, true, false
				if v, ok := slowField(s, "Query_time:"); ok {
					cur.seconds = slowSeconds(v)
				}
				if v, ok := slowField(s, "Rows_examined:"); ok {
					cur.rowsExamined, _ = strconv.ParseUint(v, 10, 64)
				}
			case !body && (strings.HasPrefix(s, "# Schema:") || strings.HasPrefix(s, "# Thread_id:")):
				if v, ok := slowField(s, "Schema:"); ok {
					db = slowDBName(v, known)
					if open {
						cur.db = db
					}
				}
			case open && !body && len(s) > 4 && strings.EqualFold(s[:4], "use "):
				db = slowDBName(s[4:], known)
				cur.db = db
			case open && !body && strings.HasPrefix(s, "SET timestamp="):
				body = true
				sec, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(s, "SET timestamp="), ";"), 10, 64)
				if sec > 0 {
					cur.at = time.Unix(sec, 0)
				}
			}
		}
		long = false
		if err != nil {
			break
		}
	}
	flush()
	return agg.result()
}

func slowLogCandidates(fsys FS) []string {
	var out []string
	for _, dir := range mysqlDataDirs {
		entries, err := fsys.ReadDir(dir)
		if err != nil {
			continue
		}
		for n, e := range entries {
			if n >= maxDBEntries {
				break
			}
			if !e.IsDir() && strings.HasSuffix(e.Name(), "-slow.log") && e.Name() == model.PlainText(e.Name(), 120) {
				out = append(out, dir+"/"+e.Name())
			}
		}
	}
	return append(out, slowLogFixed...)
}

func SlowQueries(fsys DirFS, now time.Time, databases []model.Database) model.SlowQueries {
	known := map[string]bool{}
	for _, d := range databases {
		if d.Engine == engineMySQL {
			known[d.Name] = true
		}
	}
	for _, p := range slowLogCandidates(fsys) {
		f, err := openRegular(fsys.path(p))
		if err != nil {
			continue
		}
		fi, err := f.Stat()
		if err != nil {
			_ = f.Close()
			continue
		}
		if fi.Size() > slowTailBytes {
			if _, err := f.Seek(fi.Size()-slowTailBytes, io.SeekStart); err != nil {
				_ = f.Close()
				continue
			}
		}
		out := ParseSlowLog(io.LimitReader(f, slowTailBytes), now, known)
		_ = f.Close()
		out.File = model.PlainText(p, 200)
		return out
	}
	return model.SlowQueries{Databases: []model.SlowDatabase{}}
}
