package inventory

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	showBatch     = 64
	maxUnitFiles  = 128
	adminUnitsDir = "/etc/systemd/system/"
)

func installedUnitNames(ctx context.Context, r Runner, loaded []string) []string {
	out, err := r.Run(ctx, "systemctl", "list-unit-files", "--type=service", "--no-legend", "--no-pager", "--plain")
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	for _, n := range loaded {
		seen[n] = true
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || !strings.HasSuffix(f[0], ".service") || strings.Contains(f[0], "@.") || seen[f[0]] {
			continue
		}
		if f[1] != "enabled" && f[1] != "disabled" {
			continue
		}
		seen[f[0]] = true
		names = append(names, f[0])
		if len(names) == maxUnitFiles {
			break
		}
	}
	return names
}

func listUnitNames(ctx context.Context, r Runner, typ string) ([]string, error) {
	out, err := r.Run(ctx, "systemctl", "list-units", "--type="+typ, "--all", "--no-legend", "--no-pager", "--plain")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && strings.HasSuffix(f[0], "."+typ) {
			names = append(names, f[0])
		}
	}
	return names, nil
}

func showUnits(ctx context.Context, r Runner, names []string, props string) ([]map[string]string, error) {
	var out []map[string]string
	for i := 0; i < len(names); i += showBatch {
		end := min(i+showBatch, len(names))
		args := append([]string{"show", "--timestamp=unix", "-p", props, "--"}, names[i:end]...)
		b, err := r.Run(ctx, "systemctl", args...)
		if err != nil {
			return out, err
		}
		out = append(out, parseShow(string(b))...)
	}
	return out, nil
}

func parseShow(s string) []map[string]string {
	var out []map[string]string
	cur := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) == "" {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = map[string]string{}
			}
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			cur[k] = v
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func parseTimestamp(v string) time.Time {
	v = strings.TrimSpace(v)
	if v == "" || v == "n/a" || v == "0" {
		return time.Time{}
	}
	if rest, ok := strings.CutPrefix(v, "@"); ok {
		sec, err := strconv.ParseInt(rest, 10, 64)
		if err == nil && sec > 0 {
			return time.Unix(sec, 0)
		}
		return time.Time{}
	}
	if t, err := time.Parse("Mon 2006-01-02 15:04:05 MST", v); err == nil {
		return t
	}
	return time.Time{}
}

func Units(ctx context.Context, r Runner) ([]model.Unit, error) {
	names, err := listUnitNames(ctx, r, "service")
	if err != nil || len(names) == 0 {
		return nil, err
	}
	loaded := map[string]bool{}
	for _, n := range names {
		loaded[n] = true
	}
	names = append(names, installedUnitNames(ctx, r, names)...)
	rows, err := showUnits(ctx, r, names, "Id,Description,ActiveState,SubState,UnitFileState,NRestarts,MainPID,MemoryMax,WorkingDirectory,User,FragmentPath,ActiveEnterTimestamp,Result,ExecMainStatus,Type,InactiveEnterTimestamp")
	units := make([]model.Unit, 0, len(rows))
	for _, m := range rows {
		if !loaded[m["Id"]] && !strings.HasPrefix(m["FragmentPath"], adminUnitsDir) {
			continue
		}
		u := model.Unit{
			Name:          m["Id"],
			Description:   m["Description"],
			ActiveState:   m["ActiveState"],
			SubState:      m["SubState"],
			UnitFileState: m["UnitFileState"],
			WorkingDir:    m["WorkingDirectory"],
			User:          m["User"],
			FragmentPath:  m["FragmentPath"],
			StartedAt:     parseTimestamp(m["ActiveEnterTimestamp"]),
			Result:        m["Result"],
			Type:          m["Type"],
			StoppedAt:     parseTimestamp(m["InactiveEnterTimestamp"]),
		}
		u.NRestarts, _ = strconv.Atoi(m["NRestarts"])
		u.ExitStatus, _ = strconv.Atoi(m["ExecMainStatus"])
		pid, _ := strconv.ParseInt(m["MainPID"], 10, 32)
		u.MainPID = int32(pid)
		if mm, err := strconv.ParseUint(m["MemoryMax"], 10, 64); err == nil {
			u.MemoryMaxBytes = mm
		}
		if u.Name != "" {
			units = append(units, u)
		}
	}
	return units, err
}

func Timers(ctx context.Context, r Runner) ([]model.Timer, error) {
	names, err := listUnitNames(ctx, r, "timer")
	if err != nil || len(names) == 0 {
		return nil, err
	}
	rows, err := showUnits(ctx, r, names, "Id,Unit,ActiveState,NextElapseUSecRealtime,LastTriggerUSec")
	timers := make([]model.Timer, 0, len(rows))
	for _, m := range rows {
		if m["Id"] == "" {
			continue
		}
		timers = append(timers, model.Timer{
			Name:        m["Id"],
			Activates:   m["Unit"],
			ActiveState: m["ActiveState"],
			NextRunAt:   parseTimestamp(m["NextElapseUSecRealtime"]),
			LastRunAt:   parseTimestamp(m["LastTriggerUSec"]),
		})
	}
	return timers, err
}
