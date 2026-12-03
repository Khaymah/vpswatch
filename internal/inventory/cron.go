package inventory

import (
	"path"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

func Cron(fsys FS, redact func(string) string) []model.CronEntry {
	var out []model.CronEntry
	out = append(out, parseCrontab(fsys, "etc/crontab", "", true, redact)...)
	for _, dir := range []struct {
		path     string
		withUser bool
	}{{"etc/cron.d", true}, {"var/spool/cron/crontabs", false}, {"var/spool/cron", false}} {
		entries, err := fsys.ReadDir(dir.path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			user := ""
			if !dir.withUser {
				user = e.Name()
			}
			out = append(out, parseCrontab(fsys, path.Join(dir.path, e.Name()), user, dir.withUser, redact)...)
		}
	}
	return out
}

func parseCrontab(fsys FS, name, user string, withUser bool, redact func(string) string) []model.CronEntry {
	b, err := fsys.ReadFile(name)
	if err != nil {
		return nil
	}
	var out []model.CronEntry
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		schedFields := 5
		if strings.HasPrefix(f[0], "@") {
			schedFields = 1
		} else if strings.Contains(f[0], "=") {
			continue
		}
		need := schedFields + 1
		if withUser {
			need++
		}
		if len(f) < need {
			continue
		}
		e := model.CronEntry{Source: "/" + name, User: user, Schedule: strings.Join(f[:schedFields], " ")}
		rest := f[schedFields:]
		if withUser {
			e.User, rest = rest[0], rest[1:]
		}
		e.Command = strings.Join(rest, " ")
		if redact != nil {
			e.Command = redact(e.Command)
		}
		out = append(out, e)
	}
	return out
}
