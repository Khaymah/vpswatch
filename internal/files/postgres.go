package files

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	pgCatalogFile     = "global/1262"
	pgCatalogMaxBytes = 1 << 20
	pgPageHeader      = 24
	pgNameLen         = 64
	pgHeapHasOID      = 0x0008
	pgXmaxCommitted   = 0x0400
	pgXmaxInvalid     = 0x0800
	pgLineNormal      = 1
	pgStamp           = "2006-01-02 15:04:05"
)

var (
	pgLogDirs    = []string{"/var/log/postgresql", "/www/server/pgsql/logs"}
	pgDurationRe = regexp.MustCompile(`LOG:  duration: ([0-9]{1,9}(\.[0-9]{1,6})?) ms(  (statement|execute|parse|bind)\b|$)`)
	pgUserDBRe   = regexp.MustCompile(`(^|\s)[^\s@=,]+@([^\s@=,]+)\s`)
	pgDBKeyRe    = regexp.MustCompile(`\bdb=([^\s,]+)`)
	pgLevelRe    = regexp.MustCompile(`\b(LOG|ERROR|STATEMENT|FATAL|PANIC|WARNING|NOTICE|DETAIL|HINT|CONTEXT|QUERY|INFO|DEBUG[1-5]?):  `)
	pgSystemDBs  = map[string]bool{"postgres": true, "template0": true, "template1": true}
)

func pgName(raw []byte) string {
	end := bytes.IndexByte(raw, 0)
	if end <= 0 || len(bytes.Trim(raw[end:], "\x00")) != 0 {
		return ""
	}
	name := model.PlainText(string(raw[:end]), pgNameLen)
	if name != string(raw[:end]) {
		return ""
	}
	return name
}

func ParsePGDatabases(b []byte) map[uint32]string {
	type cand struct {
		name string
		live bool
	}
	found := map[uint32][]cand{}
	if len(b) < pgPageHeader {
		return nil
	}
	size := int(binary.LittleEndian.Uint16(b[18:20]) & 0xFF00)
	if size < 8192 || size > 32768 || size&(size-1) != 0 {
		return nil
	}
	for page := 0; page+size <= len(b); page += size {
		pg := b[page : page+size]
		lower := int(binary.LittleEndian.Uint16(pg[12:14]))
		if lower < pgPageHeader || lower > size {
			continue
		}
		for at := pgPageHeader; at+4 <= lower; at += 4 {
			item := binary.LittleEndian.Uint32(pg[at : at+4])
			off, flags, length := int(item&0x7FFF), (item>>15)&3, int(item>>17)
			if flags != pgLineNormal || off+23 > size || off+length > size {
				continue
			}
			xmax := binary.LittleEndian.Uint32(pg[off+4 : off+8])
			infomask := binary.LittleEndian.Uint16(pg[off+20 : off+22])
			hoff := int(pg[off+22])
			data := off + hoff
			oidAt, nameAt := data, data+4
			if infomask&pgHeapHasOID != 0 {
				oidAt, nameAt = data-4, data
			}
			if hoff < 23 || oidAt < off || nameAt+pgNameLen > off+length {
				continue
			}
			name := pgName(pg[nameAt : nameAt+pgNameLen])
			if name == "" || (xmax != 0 && infomask&pgXmaxCommitted != 0 && infomask&pgXmaxInvalid == 0) {
				continue
			}
			oid := binary.LittleEndian.Uint32(pg[oidAt : oidAt+4])
			found[oid] = append(found[oid], cand{name: name, live: xmax == 0 || infomask&pgXmaxInvalid != 0})
		}
	}
	out := map[uint32]string{}
	for oid, list := range found {
		pick, sure := "", 0
		for _, c := range list {
			if c.live {
				pick = c.name
				sure++
			}
		}
		if sure == 0 && len(list) == 1 {
			pick, sure = list[0].name, 1
		}
		if sure == 1 {
			out[oid] = pick
		}
	}
	return out
}

func pgDatabaseNames(fsys DirFS, base string) map[uint32]string {
	if _, err := fsys.Readlink(path.Join(path.Dir(base), path.Dir(pgCatalogFile))); err == nil {
		return nil
	}
	f, err := openRegular(fsys.path(path.Join(path.Dir(base), pgCatalogFile)))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, pgCatalogMaxBytes))
	if err != nil {
		return nil
	}
	return ParsePGDatabases(b)
}

func pgLogTime(line string) time.Time {
	if len(line) < len(pgStamp) {
		return time.Time{}
	}
	rest := line[len(pgStamp):]
	if strings.HasPrefix(rest, ".") {
		n := 1
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		rest = rest[n:]
	}
	loc := time.Local
	if zone, _, ok := strings.Cut(strings.TrimPrefix(rest, " "), " "); ok {
		switch {
		case zone == "UTC" || zone == "GMT":
			loc = time.UTC
		case len(zone) >= 3 && (zone[0] == '+' || zone[0] == '-'):
			if h, err := strconv.Atoi(zone[:3]); err == nil && h >= -14 && h <= 14 {
				loc = time.FixedZone(zone, h*3600)
			}
		}
	}
	at, err := time.ParseInLocation(pgStamp, line[:len(pgStamp)], loc)
	if err != nil {
		return time.Time{}
	}
	return at
}

func pgLogDB(prefix string, known map[string]bool) string {
	name := ""
	if m := pgDBKeyRe.FindStringSubmatch(prefix); m != nil {
		name = m[1]
	} else if m := pgUserDBRe.FindStringSubmatch(prefix); m != nil {
		name = m[2]
	}
	if !known[name] {
		return ""
	}
	return name
}

func ParsePGSlowLog(r io.Reader, now time.Time, known map[string]bool) model.SlowQueries {
	agg := newSlowAgg(now)
	br := bufio.NewReaderSize(r, slowLineBytes)
	long := false
	for {
		line, err := br.ReadSlice('\n')
		full := !errors.Is(err, bufio.ErrBufferFull)
		if len(line) > 0 && !long && line[0] != '\t' && line[0] != ' ' && bytes.IndexByte(line, 0) < 0 {
			s := strings.TrimRight(string(line), "\r\n")
			if loc := pgDurationRe.FindStringSubmatchIndex(s); loc != nil && !pgLevelRe.MatchString(s[:loc[0]]) {
				ms, _ := strconv.ParseFloat(s[loc[2]:loc[3]], 64)
				agg.add(slowEntry{db: pgLogDB(s[:loc[0]], known), seconds: slowSeconds(strconv.FormatFloat(ms/1000, 'f', 6, 64)), at: pgLogTime(s)})
			}
		}
		long = !full
		if err != nil && full {
			break
		}
	}
	return agg.result()
}

func pgLogCandidates(fsys FS, dataDirs []string) []string {
	dirs := append([]string{}, pgLogDirs...)
	for _, d := range dataDirs {
		dirs = append(dirs, d+"/log", d+"/pg_log")
	}
	best, bestAt := "", time.Time{}
	for _, dir := range dirs {
		if _, err := fsys.Readlink(dir); err == nil {
			continue
		}
		entries, err := fsys.ReadDir(dir)
		if err != nil {
			continue
		}
		for n, e := range entries {
			if n >= maxDBEntries {
				break
			}
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") || e.Name() != model.PlainText(e.Name(), 120) {
				continue
			}
			if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() && fi.ModTime().After(bestAt) {
				best, bestAt = dir+"/"+e.Name(), fi.ModTime()
			}
		}
	}
	if best == "" {
		return nil
	}
	return []string{best}
}

func PGSlowQueries(fsys DirFS, now time.Time, databases []model.Database) model.SlowQueries {
	known := map[string]bool{}
	dirs := map[string]bool{}
	var dataDirs []string
	for _, d := range databases {
		if d.Engine != enginePostgres {
			continue
		}
		known[d.Name] = true
		if dir := path.Dir(path.Dir(d.Path)); !dirs[dir] {
			dirs[dir] = true
			dataDirs = append(dataDirs, dir)
		}
	}
	for _, p := range pgLogCandidates(fsys, dataDirs) {
		f, err := openRegular(fsys.path(p))
		if err != nil {
			continue
		}
		fi, err := f.Stat()
		if err == nil && fi.Size() > slowTailBytes {
			_, err = f.Seek(fi.Size()-slowTailBytes, io.SeekStart)
		}
		if err != nil {
			_ = f.Close()
			continue
		}
		out := ParsePGSlowLog(io.LimitReader(f, slowTailBytes), now, known)
		_ = f.Close()
		out.File = model.PlainText(p, 200)
		return out
	}
	return model.SlowQueries{Databases: []model.SlowDatabase{}}
}
