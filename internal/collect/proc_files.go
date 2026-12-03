package collect

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

func ListPIDs(src Source) ([]int32, error) {
	entries, err := src.ReadDir("proc")
	if err != nil {
		return nil, fmt.Errorf("collect: list proc: %w", err)
	}
	pids := make([]int32, 0, len(entries))
	for _, e := range entries {
		n, err := strconv.ParseInt(e.Name(), 10, 32)
		if err != nil || n <= 0 {
			continue
		}
		pids = append(pids, int32(n))
	}
	return pids, nil
}

func ReadCmdline(src Source, pid int32) ([]string, error) {
	name := procPath(pid, "cmdline")
	b, err := src.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("collect: read %s: %w", name, err)
	}
	b = bytes.TrimRight(b, "\x00")
	if len(b) == 0 {
		return nil, nil
	}
	return strings.Split(string(b), "\x00"), nil
}

func ReadExe(src Source, pid int32) (string, error) {
	name := procPath(pid, "exe")
	p, err := src.Readlink(name)
	if err != nil {
		return "", fmt.Errorf("collect: readlink %s: %w", name, err)
	}
	return p, nil
}

func ReadCgroupPath(src Source, pid int32) (string, error) {
	name := procPath(pid, "cgroup")
	b, err := src.ReadFile(name)
	if err != nil {
		return "", fmt.Errorf("collect: read %s: %w", name, err)
	}
	path := ""
	eachLine(b, func(line string) {
		if rest, ok := strings.CutPrefix(line, "0::"); ok {
			path = rest
		}
	})
	return path, nil
}

func CountFDs(src Source, pid int32) (int, error) {
	name := procPath(pid, "fd")
	entries, err := src.ReadDir(name)
	if err != nil {
		return 0, fmt.Errorf("collect: list %s: %w", name, err)
	}
	return len(entries), nil
}
