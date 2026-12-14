package collect

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var fixtureBoot = time.Unix(1700000000, 0)

type fixture struct {
	t      *testing.T
	proc   string
	cgroup string
	clock  time.Time
	c      *Loop
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	copyTree(t, "testdata", root)
	f := &fixture{t: t, proc: filepath.Join(root, "proc"), cgroup: filepath.Join(root, "cgroup"), clock: fixtureBoot.Add(100 * time.Second)}
	src, err := NewSource(f.proc, f.cgroup)
	if err != nil {
		t.Fatal(err)
	}
	f.c = New(src)
	f.c.now = func() time.Time { return f.clock }
	return f
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		dst := filepath.Join(to, rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(target, dst)
		case d.IsDir():
			return os.MkdirAll(dst, 0o755)
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(dst, data, 0o644)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) collect(slow bool, advance time.Duration) snapshotView {
	f.t.Helper()
	f.clock = f.clock.Add(advance)
	s, err := f.c.Collect(slow)
	if err != nil {
		f.t.Fatalf("collect: %v", err)
	}
	return snapshotView{s}
}

func (f *fixture) replace(rel, old, repl string) {
	f.t.Helper()
	path := filepath.Join(filepath.Dir(f.proc), rel)
	data, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		f.t.Fatalf("%s: %q not found", rel, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, repl, 1)), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	path := filepath.Join(filepath.Dir(f.proc), rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) remove(rel string) {
	f.t.Helper()
	if err := os.RemoveAll(filepath.Join(filepath.Dir(f.proc), rel)); err != nil {
		f.t.Fatal(err)
	}
}
