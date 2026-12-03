package collect

import (
	"fmt"
	"strconv"
	"strings"
)

const pfKthread = 0x00200000

type ProcStat struct {
	PID         int32
	Comm        string
	State       string
	PPID        int32
	Flags       uint64
	UTimeTicks  uint64
	STimeTicks  uint64
	NumThreads  int
	StartTicks  uint64
	IsKernelThd bool
}

func (s ProcStat) CPUTicks() uint64 { return s.UTimeTicks + s.STimeTicks }

func ReadProcStat(src Source, pid int32) (ProcStat, error) {
	name := procPath(pid, "stat")
	b, err := src.ReadFile(name)
	if err != nil {
		return ProcStat{}, fmt.Errorf("collect: read %s: %w", name, err)
	}
	return parseProcStat(pid, string(b))
}

func parseProcStat(pid int32, s string) (ProcStat, error) {
	open := strings.IndexByte(s, '(')
	end := strings.LastIndexByte(s, ')')
	if open < 0 || end < open {
		return ProcStat{}, fmt.Errorf("collect: parse stat of %d: %w", pid, ErrBadFormat)
	}
	f := strings.Fields(s[end+1:])
	if len(f) < 22 {
		return ProcStat{}, fmt.Errorf("collect: parse stat of %d: %w", pid, ErrBadFormat)
	}
	ppid, _ := strconv.ParseInt(f[1], 10, 32)
	threads, _ := strconv.Atoi(f[17])
	st := ProcStat{
		PID:        pid,
		Comm:       s[open+1 : end],
		State:      f[0],
		PPID:       int32(ppid),
		Flags:      parseUint(f[6]),
		UTimeTicks: parseUint(f[11]),
		STimeTicks: parseUint(f[12]),
		NumThreads: threads,
		StartTicks: parseUint(f[19]),
	}
	st.IsKernelThd = st.Flags&pfKthread != 0
	return st, nil
}

func procPath(pid int32, name string) string {
	return "proc/" + strconv.FormatInt(int64(pid), 10) + "/" + name
}
