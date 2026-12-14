package collect

import "testing"

func TestReadCgroup_KernelField(t *testing.T) {
	st, err := ReadCgroup(fixture, "/system.slice/nginx.service")
	if err != nil {
		t.Fatal(err)
	}
	if st.UsageUsec != 5000000 || st.Mem.AnonBytes != 25165824 || st.Mem.KernelBytes != 2097152 {
		t.Errorf("got %+v", st)
	}
	if st.Mem.ShmemBytes != 1048576 || st.Mem.FileBytes != 41943040-1048576 {
		t.Errorf("file/shmem split %+v", st.Mem)
	}
}

func TestReadCgroup_KernelFallbackAndSwap(t *testing.T) {
	st, err := ReadCgroup(fixture, "/system.slice/api.service")
	if err != nil {
		t.Fatal(err)
	}
	if st.Mem.KernelBytes != 65536+131072+1048576 || st.Mem.SwapBytes != 4096 {
		t.Errorf("got %+v", st.Mem)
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
