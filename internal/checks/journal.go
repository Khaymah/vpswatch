package checks

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Khaymah/vpswatch/internal/applog"
	"github.com/Khaymah/vpswatch/internal/inventory"
	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	journalWindow   = "-24h"
	journalMaxLines = 20000
	maxJournalLine  = 64 << 10
	maxNameLen      = 32
	maxJournalRows  = 200
)

type JournalEntry struct {
	At      time.Time
	Ident   string
	Unit    string
	Message string
	Root    bool
	Kernel  bool
}

type rawEntry struct {
	UID       string          `json:"_UID"`
	Transport string          `json:"_TRANSPORT"`
	Ident     string          `json:"SYSLOG_IDENTIFIER"`
	Unit      string          `json:"_SYSTEMD_UNIT"`
	Realtime  string          `json:"__REALTIME_TIMESTAMP"`
	Message   json.RawMessage `json:"MESSAGE"`
}

func messageText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var b []byte
	var ints []int
	if json.Unmarshal(raw, &ints) == nil {
		for _, n := range ints {
			if n < 0 || n > 255 {
				return ""
			}
			b = append(b, byte(n))
		}
		if utf8.Valid(b) {
			return string(b)
		}
	}
	return ""
}

func ParseJournal(out []byte) []JournalEntry {
	if len(out) > maxJournal {
		out = out[len(out)-maxJournal:]
		if i := bytes.IndexByte(out, '\n'); i >= 0 {
			out = out[i+1:]
		}
	}
	var entries []JournalEntry
	for len(out) > 0 {
		var line []byte
		line, out, _ = bytes.Cut(out, []byte{'\n'})
		if len(line) > maxJournalLine {
			continue
		}
		var r rawEntry
		if json.Unmarshal(line, &r) != nil {
			continue
		}
		usec, err := strconv.ParseInt(r.Realtime, 10, 64)
		if err != nil || usec <= 0 {
			continue
		}
		msg := messageText(r.Message)
		if msg == "" {
			continue
		}
		entries = append(entries, JournalEntry{
			At:      time.UnixMicro(usec),
			Ident:   r.Ident,
			Unit:    r.Unit,
			Message: strings.ReplaceAll(msg, "\n", " "),
			Root:    r.UID == "0",
			Kernel:  r.Transport == "kernel",
		})
	}
	return entries
}

func readJournal(ctx context.Context, r inventory.Runner, filter ...string) (entries []JournalEntry, full, ok bool) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := append([]string{"--since", journalWindow, "-n", strconv.Itoa(journalMaxLines), "-o", "json", "--no-pager", "-q"}, filter...)
	b, err := r.Run(cctx, "journalctl", args...)
	if err != nil {
		return nil, false, false
	}
	full = len(b) > maxJournal || bytes.Count(b, []byte{'\n'}) >= journalMaxLines
	return ParseJournal(b), full, true
}

func safeName(s string) string {
	if s == "" {
		return "?"
	}
	var b strings.Builder
	for i, c := range s {
		if i >= maxNameLen {
			break
		}
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-', c == ':', c == '/', c == '@', c == '+':
			b.WriteRune(c)
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

var cronCmdRe = regexp.MustCompile(`^\((\S+)\) CMD \((.*)\)$`)

func CronRuns(entries []JournalEntry, cron []model.CronEntry, redact func(string) string) ([]model.CronRun, int) {
	type key struct{ user, command string }
	index := map[key][]int{}
	for i, c := range cron {
		user := c.User
		if user == "" {
			user = "root"
		}
		k := key{user, c.Command}
		index[k] = append(index[k], i)
	}
	runs := map[int]*model.CronRun{}
	unknown := 0
	for _, e := range entries {
		if !e.Root || (e.Ident != "CRON" && e.Ident != "CROND" && e.Ident != "crond") {
			continue
		}
		m := cronCmdRe.FindStringSubmatch(e.Message)
		if m == nil {
			continue
		}
		cmd := strings.TrimSpace(m[2])
		if redact != nil {
			cmd = redact(cmd)
		}
		matches := index[key{m[1], cmd}]
		if len(matches) == 0 {
			unknown++
			continue
		}
		for _, i := range matches {
			r := runs[i]
			if r == nil {
				c := cron[i]
				r = &model.CronRun{User: c.User, Schedule: c.Schedule, Command: c.Command}
				runs[i] = r
			}
			r.Runs24h++
			if e.At.After(r.LastRunAt) {
				r.LastRunAt = e.At
			}
		}
	}
	out := make([]model.CronRun, 0, len(runs))
	for _, r := range runs {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastRunAt.After(out[j].LastRunAt) })
	return out, unknown
}

var (
	oomRe      = regexp.MustCompile(`Killed process \d+ \(([^)]*)\)`)
	segfaultRe = regexp.MustCompile(`^(?:traps: )?(\S+?)\[\d+\]:? (?:segfault at|general protection fault)`)
)

func KernelCrashes(entries []JournalEntry) []model.KernelCrash {
	type key struct{ kind, proc string }
	found := map[key]*model.KernelCrash{}
	for _, e := range entries {
		if !e.Kernel {
			continue
		}
		kind, proc := "", ""
		if m := oomRe.FindStringSubmatch(e.Message); m != nil {
			kind, proc = model.CrashOOM, m[1]
		} else if m := segfaultRe.FindStringSubmatch(e.Message); m != nil {
			kind, proc = model.CrashSegfault, m[1]
		} else {
			continue
		}
		k := key{kind, safeName(proc)}
		c := found[k]
		if c == nil {
			if len(found) >= maxJournalRows {
				continue
			}
			c = &model.KernelCrash{Kind: kind, Process: k.proc}
			found[k] = c
		}
		c.Count++
		if e.At.After(c.LastAt) {
			c.LastAt = e.At
		}
	}
	out := make([]model.KernelCrash, 0, len(found))
	for _, c := range found {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastAt.After(out[j].LastAt) })
	return out
}

var (
	sudoTargetRe = regexp.MustCompile(`(?:^|; )USER=(\S+) ;$`)
	sudoFailRe   = regexp.MustCompile(`^(\d+) incorrect password attempts?`)
)

func SudoUses(entries []JournalEntry) []model.SudoUse {
	type key struct{ user, target string }
	found := map[key]*model.SudoUse{}
	for _, e := range entries {
		if !e.Root || e.Ident != "sudo" {
			continue
		}
		msg := e.Message
		if i := strings.Index(msg, "COMMAND="); i >= 0 {
			msg = msg[:i]
		}
		user, rest, ok := strings.Cut(strings.TrimSpace(msg), " : ")
		if !ok || strings.ContainsAny(user, " ;=") {
			continue
		}
		failed := 0
		if m := sudoFailRe.FindStringSubmatch(rest); m != nil {
			failed, _ = strconv.Atoi(m[1])
		} else if strings.HasPrefix(rest, "user NOT in sudoers") || strings.HasPrefix(rest, "command not allowed") {
			failed = 1
		}
		m := sudoTargetRe.FindStringSubmatch(rest)
		if m == nil {
			continue
		}
		k := key{safeName(user), safeName(m[1])}
		u := found[k]
		if u == nil {
			if len(found) >= maxJournalRows {
				continue
			}
			u = &model.SudoUse{User: k.user, Target: k.target}
			found[k] = u
		}
		if failed > 0 {
			u.Failed += failed
		} else {
			u.Count++
		}
		if e.At.After(u.LastAt) {
			u.LastAt = e.At
		}
	}
	out := make([]model.SudoUse, 0, len(found))
	for _, u := range found {
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastAt.After(out[j].LastAt) })
	return out
}

var (
	newUserRe  = regexp.MustCompile(`^new user: name=([^,\s]+), UID=(\d+)`)
	addGroupRe = regexp.MustCompile(`^add '([^']+)' to (?:shadow )?group '([^']+)'`)
	gpasswdRe  = regexp.MustCompile(`^user (\S+) added by \S+ to group (\S+)`)
	adminGroup = map[string]bool{"sudo": true, "wheel": true, "admin": true, "root": true}
)

func AccountChanges(entries []JournalEntry) []model.AccountChange {
	var out []model.AccountChange
	seen := map[string]int{}
	for _, e := range entries {
		if !e.Root || len(out) >= maxJournalRows {
			continue
		}
		var c model.AccountChange
		switch e.Ident {
		case "useradd":
			m := newUserRe.FindStringSubmatch(e.Message)
			if m == nil {
				continue
			}
			uid, _ := strconv.Atoi(m[2])
			c = model.AccountChange{Kind: model.AccountNew, User: safeName(m[1]), UID: uid}
		case "usermod", "gpasswd":
			m := addGroupRe.FindStringSubmatch(e.Message)
			if m == nil {
				m = gpasswdRe.FindStringSubmatch(e.Message)
			}
			if m == nil || !adminGroup[m[2]] {
				continue
			}
			c = model.AccountChange{Kind: model.AccountAdmin, User: safeName(m[1]), Group: m[2]}
		default:
			continue
		}
		c.At = e.At
		k := c.Kind + "|" + c.User + "|" + c.Group
		if i, ok := seen[k]; ok {
			if c.At.After(out[i].At) {
				out[i].At = c.At
			}
			continue
		}
		seen[k] = len(out)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

func Journal(ctx context.Context, r inventory.Runner, cron []model.CronEntry, redact func(string) string) model.JournalState {
	st := model.JournalState{}
	if entries, full, ok := readJournal(ctx, r, "_UID=0", "-t", "CRON", "-t", "CROND", "-t", "crond"); ok {
		st.Known, st.CronPartial = true, full
		st.CronRuns, st.CronUnknown = CronRuns(entries, cron, redact)
	}
	if entries, _, ok := readJournal(ctx, r, "-k", "-p", "warning"); ok {
		st.KernelKnown = true
		st.Crashes = KernelCrashes(entries)
	}
	if entries, _, ok := readJournal(ctx, r, "_UID=0", "-t", "sudo", "-t", "useradd", "-t", "usermod", "-t", "gpasswd"); ok {
		st.SecurityKnown = true
		st.Sudo = SudoUses(entries)
		st.Accounts = AccountChanges(entries)
	}
	return st
}

var unitNameRe = regexp.MustCompile(`^[A-Za-z0-9@._:-]{1,200}\.service$`)

func ValidUnit(name string) bool {
	return unitNameRe.MatchString(name) && !strings.HasPrefix(name, "-")
}

func ServiceErrors(ctx context.Context, r inventory.Runner, unit string) ([]model.LogErrorGroup, bool) {
	if !ValidUnit(unit) {
		return nil, false
	}
	entries, _, ok := readJournal(ctx, r, "-u", unit, "-p", "err")
	if !ok {
		return nil, false
	}
	return UnitErrors(entries, unit), true
}

func UnitErrors(entries []JournalEntry, unit string) []model.LogErrorGroup {
	var lines []applog.Line
	for _, e := range entries {
		if e.Unit == unit || (e.Root && e.Ident == "systemd") {
			lines = append(lines, applog.Line{Message: e.Message, At: e.At})
		}
	}
	return applog.GroupLines(lines, unit)
}
