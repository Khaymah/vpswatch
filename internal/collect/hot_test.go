package collect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHotFiles_RereadsKeptFileAndReopensWhenItGoesStale(t *testing.T) {
	root := t.TempDir()
	name := "proc/7/stat"
	full := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := NewDirSource(root)
	h := newHotFiles(src)
	write("first")
	if b, err := h.read(src, name); err != nil || string(b) != "first" {
		t.Fatalf("read = %q, %v", b, err)
	}
	write(strings.Repeat("x", 9000))
	if b, err := h.read(src, name); err != nil || len(b) != 9000 {
		t.Fatalf("grown read = %d bytes, %v", len(b), err)
	}
	write("")
	if _, err := h.read(src, name); err == nil {
		t.Fatal("an empty read, as from an exited process, was accepted")
	}
	if len(h.files) != 0 {
		t.Fatal("the stale handle was kept")
	}
	write("reused")
	if b, err := h.read(src, name); err != nil || string(b) != "reused" {
		t.Fatalf("read after the file was replaced = %q, %v", b, err)
	}
	h.sweep()
	if len(h.files) != 1 {
		t.Fatalf("a file used this round was closed: %d open", len(h.files))
	}
	h.sweep()
	if len(h.files) != 0 {
		t.Fatalf("an unused file stayed open: %d open", len(h.files))
	}
}
