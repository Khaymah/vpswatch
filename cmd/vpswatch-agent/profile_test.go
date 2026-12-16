package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteProfiles_WritesCPUAndHeapIntoStateDir(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 16, 13, 30, 0, 0, time.UTC)
	cpu, heap, err := writeProfiles(context.Background(), dir, now, 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if cpu != filepath.Join(dir, "cpu-20261216-133000.pprof") || heap != filepath.Join(dir, "heap-20261216-133000.pprof") {
		t.Fatalf("paths = %s %s", cpu, heap)
	}
	for _, p := range []string{cpu, heap} {
		if st, err := os.Stat(p); err != nil || st.Size() == 0 {
			t.Fatalf("%s: %v", p, err)
		}
	}
	if _, _, err := writeProfiles(context.Background(), dir, now, time.Millisecond); err == nil {
		t.Fatal("second profile with the same stamp overwrote the first")
	}
}
