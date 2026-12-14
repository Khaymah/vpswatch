//go:build linux

package collect

import (
	"os"
	"testing"
)

func TestLiveSelf(t *testing.T) {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		t.Skip("no /proc")
	}
	src, err := NewSource("/proc", "/sys/fs/cgroup")
	if err != nil {
		t.Fatal(err)
	}
	c := New(src)
	if _, err := c.Collect(true); err != nil {
		t.Fatal(err)
	}
	s, err := c.Collect(false)
	if err != nil {
		t.Fatal(err)
	}
	pid := int32(os.Getpid())
	for _, p := range s.Procs {
		if p.Key.PID == pid {
			if p.Comm == "" || p.RSSBytes == 0 || p.Exe == "" {
				t.Fatalf("self: %+v", p)
			}
			return
		}
	}
	t.Fatalf("pid %d missing from %d procs", pid, len(s.Procs))
}
