package collect

import "github.com/prometheus/procfs"

type procStatus struct {
	UID       uint32
	SwapBytes uint64
}

func readProcStatus(p procfs.Proc) (procStatus, error) {
	st, err := p.NewStatus()
	if err != nil {
		return procStatus{}, err
	}
	return procStatus{UID: uint32(st.UIDs[1]), SwapBytes: st.VmSwap}, nil
}
