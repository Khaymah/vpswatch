package files

import (
	"bufio"
	"bytes"
	"errors"
	"io"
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
)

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

func slowDBName(s string) string {
	return model.PlainText(strings.Trim(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), ";")), "`"), 64)
}

func ParseSlowLog(r io.Reader, now time.Time) model.SlowQueries {
	out := model.SlowQueries{Known: true, Databases: []model.SlowDatabase{}}
	byDB := map[string]*model.SlowDatabase{}
	totals := map[string]float64{}
	var cur slowEntry
	open, db := false, ""
	flush := func() {
		if !open {
			return
		}
		open = false
		if cur.at.IsZero() || cur.at.After(now) || now.Sub(cur.at) > slowWindow {
			return
		}
		out.Count24h++
		if cur.seconds > out.MaxSeconds {
			out.MaxSeconds = cur.seconds
		}
		if cur.at.After(out.LastAt) {
			out.LastAt = cur.at
		}
		d, ok := byDB[cur.db]
		if !ok {
			if len(byDB) >= maxSlowDBs {
				return
			}
			d = &model.SlowDatabase{Name: cur.db}
			byDB[cur.db] = d
		}
		d.Count++
		totals[cur.db] += cur.seconds
		d.MaxSeconds = max(d.MaxSeconds, cur.seconds)
		d.MaxRowsExamined = max(d.MaxRowsExamined, cur.rowsExamined)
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
			case strings.HasPrefix(s, "# Query_time:"):
				flush()
				cur, open = slowEntry{db: db}, true
				if v, ok := slowField(s, "Query_time:"); ok {
					cur.seconds, _ = strconv.ParseFloat(v, 64)
				}
				if v, ok := slowField(s, "Rows_examined:"); ok {
					cur.rowsExamined, _ = strconv.ParseUint(v, 10, 64)
				}
			case strings.HasPrefix(s, "# Schema:"):
				if v, ok := slowField(s, "Schema:"); ok && v != "QC_hit:" {
					db = slowDBName(v)
					if open {
						cur.db = db
					}
				}
			case len(s) > 4 && strings.EqualFold(s[:4], "use "):
				db = slowDBName(s[4:])
				if open {
					cur.db = db
				}
			case open && strings.HasPrefix(s, "SET timestamp="):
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
	for name, d := range byDB {
		d.AvgSeconds = totals[name] / float64(d.Count)
		out.Databases = append(out.Databases, *d)
	}
	sort.Slice(out.Databases, func(i, j int) bool {
		if out.Databases[i].Count != out.Databases[j].Count {
			return out.Databases[i].Count > out.Databases[j].Count
		}
		return out.Databases[i].Name < out.Databases[j].Name
	})
	return out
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
			if !e.IsDir() && strings.HasSuffix(e.Name(), "-slow.log") {
				out = append(out, dir+"/"+e.Name())
			}
		}
	}
	return append(out, slowLogFixed...)
}

func SlowQueries(fsys FS, now time.Time) model.SlowQueries {
	for _, p := range slowLogCandidates(fsys) {
		if _, err := fsys.Readlink(p); err == nil {
			continue
		}
		fi, err := fsys.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		f, err := fsys.Open(p)
		if err != nil {
			continue
		}
		if fi.Size() > slowTailBytes {
			if _, err := f.Seek(fi.Size()-slowTailBytes, io.SeekStart); err != nil {
				_ = f.Close()
				continue
			}
		}
		out := ParseSlowLog(io.LimitReader(f, slowTailBytes), now)
		_ = f.Close()
		out.File = p
		return out
	}
	return model.SlowQueries{Databases: []model.SlowDatabase{}}
}
