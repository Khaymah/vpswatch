package main

import (
	"os"
	"path/filepath"
	"strings"
)

func (a *agent) identity() (hostname, osName, kernel string) {
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(a.cfg.Agent.ProcRoot, p))
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	hostname = read("proc/sys/kernel/hostname")
	kernel = read("proc/sys/kernel/osrelease")
	osName = osRelease(read("etc/os-release"))
	if osName == "" {
		osName = osRelease(read("usr/lib/os-release"))
	}
	return hostname, osName, kernel
}

func osRelease(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}
