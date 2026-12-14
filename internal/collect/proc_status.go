package collect

import (
	"fmt"
	"strconv"
	"strings"
)

type ProcStatus struct {
	UID       uint32
	RSSBytes  uint64
	SwapBytes uint64
}

func ReadProcStatus(src Source, pid int32) (ProcStatus, error) {
	name := procPath(pid, "status")
	b, err := src.ReadFile(name)
	if err != nil {
		return ProcStatus{}, fmt.Errorf("collect: read %s: %w", name, err)
	}
	kv := keyValues(b, ":")
	var st ProcStatus
	if f := strings.Fields(kv["Uid"]); len(f) > 0 {
		uid, _ := strconv.ParseUint(f[0], 10, 32)
		st.UID = uint32(uid)
	}
	st.RSSBytes = parseKB(kv["VmRSS"])
	st.SwapBytes = parseKB(kv["VmSwap"])
	return st, nil
}
