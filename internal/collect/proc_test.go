package collect

import (
	"reflect"
	"testing"
)

func TestParseProcStat_CommWithSpacesAndParens(t *testing.T) {
	st, err := parseProcStat(7, "7 (my (odd) proc) R 1 7 7 0 -1 4194560 0 0 0 0 11 22 0 0 20 0 3 0 999 0 0")
	if err != nil {
		t.Fatal(err)
	}
	if st.Comm != "my (odd) proc" || st.State != "R" || st.PPID != 1 || st.CPUTicks() != 33 || st.NumThreads != 3 || st.StartTicks != 999 {
		t.Errorf("got %+v", st)
	}
}

func TestParseProcStat_Truncated(t *testing.T) {
	if _, err := parseProcStat(1, "1 (x) S 0"); err == nil {
		t.Error("expected error")
	}
}

func TestReadProcStat_KernelThread(t *testing.T) {
	st, err := ReadProcStat(fixture, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !st.IsKernelThd {
		t.Error("kthreadd should be a kernel thread")
	}
}

func TestReadProcStatus(t *testing.T) {
	st, err := ReadProcStatus(fixture, 813)
	if err != nil {
		t.Fatal(err)
	}
	if st.UID != 33 || st.RSSBytes != 20000*1024 {
		t.Errorf("got %+v", st)
	}
}

func TestReadProcIO(t *testing.T) {
	io, err := ReadProcIO(fixture, 900)
	if err != nil {
		t.Fatal(err)
	}
	if io.ReadBytes != 4096 || io.WriteBytes != 8192 {
		t.Errorf("got %+v", io)
	}
}

func TestReadCmdline_SplitsNul(t *testing.T) {
	c, err := ReadCmdline(fixture, 900)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/node", "/srv/api/server.js", "--token=abc123"}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("got %q", c)
	}
}

func TestReadCgroupPath_V2Line(t *testing.T) {
	p, err := ReadCgroupPath(fixture, 812)
	if err != nil {
		t.Fatal(err)
	}
	if p != "/system.slice/nginx.service" {
		t.Errorf("got %q", p)
	}
}

func TestReadExe(t *testing.T) {
	e, err := ReadExe(fixture, 900)
	if err != nil || e != "/usr/bin/node" {
		t.Errorf("got %q %v", e, err)
	}
}

func TestReadPSS(t *testing.T) {
	p, err := ReadPSS(fixture, 900)
	if err != nil || p != 75000*1024 {
		t.Errorf("got %d %v", p, err)
	}
}

func TestListPIDs_SkipsNonNumeric(t *testing.T) {
	pids, err := ListPIDs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(pids) != 5 {
		t.Errorf("got %v", pids)
	}
}
