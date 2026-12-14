package collect

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestReadFDKinds_CountsSocketsFilesAndPipesOfThisProcess(t *testing.T) {
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		t.Skip("no /proc here")
	}
	f, err := os.Open(filepath.Join(t.TempDir(), "."))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = r.Close(), w.Close() }()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	k, ok := ReadFDKinds("/", int32(os.Getpid()), 4096)
	if !ok || k.Sockets < 1 || k.Pipes < 2 || k.Files < 1 {
		t.Errorf("kinds %+v ok=%v", k, ok)
	}
	if _, ok := ReadFDKinds("/", -1, 10); ok {
		t.Error("a missing process was reported as readable")
	}
	if few, ok := ReadFDKinds("/", int32(os.Getpid()), 1); !ok || few.Sockets+few.Files+few.Pipes+few.Other > 1 {
		t.Errorf("the limit was ignored: %+v", few)
	}
}
