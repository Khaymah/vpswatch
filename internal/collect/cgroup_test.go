package collect

import "testing"

func TestReadCgroup_KernelField(t *testing.T) {
	usec, err := ReadCgroupCPU(fixture, "/system.slice/nginx.service")
	if err != nil {
		t.Fatal(err)
	}
	mem, err := ReadCgroupMem(fixture, "/system.slice/nginx.service")
	if err != nil {
		t.Fatal(err)
	}
	if usec != 5000000 || mem.AnonBytes != 25165824 || mem.KernelBytes != 2097152 {
		t.Errorf("got usec=%d mem=%+v", usec, mem)
	}
	if mem.ShmemBytes != 1048576 || mem.FileBytes != 41943040-1048576 {
		t.Errorf("file/shmem split %+v", mem)
	}
}

func TestReadCgroup_KernelFallbackAndSwap(t *testing.T) {
	mem, err := ReadCgroupMem(fixture, "/system.slice/api.service")
	if err != nil {
		t.Fatal(err)
	}
	if mem.KernelBytes != 65536+131072+1048576 || mem.SwapBytes != 4096 {
		t.Errorf("got %+v", mem)
	}
}

func TestHasCgroupV2(t *testing.T) {
	if !HasCgroupV2(fixture) {
		t.Error("fixture has cgroup v2")
	}
	if HasCgroupV2(NewDirSource(t.TempDir())) {
		t.Error("empty dir has no cgroup v2")
	}
}
