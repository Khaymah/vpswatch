package collect

import "github.com/prometheus/procfs"

type procIO struct {
	ReadBytes  uint64
	WriteBytes uint64
	OK         bool
}

func readProcIO(p procfs.Proc) procIO {
	io, err := p.IO()
	if err != nil {
		return procIO{}
	}
	return procIO{ReadBytes: io.ReadBytes, WriteBytes: io.WriteBytes, OK: true}
}
