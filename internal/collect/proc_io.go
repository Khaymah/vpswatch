package collect

import "fmt"

type ProcIO struct {
	ReadBytes  uint64
	WriteBytes uint64
}

func ReadProcIO(src Source, pid int32) (ProcIO, error) {
	name := procPath(pid, "io")
	b, err := src.ReadFile(name)
	if err != nil {
		return ProcIO{}, fmt.Errorf("collect: read %s: %w", name, err)
	}
	kv := keyValues(b, ":")
	return ProcIO{ReadBytes: parseUint(kv["read_bytes"]), WriteBytes: parseUint(kv["write_bytes"])}, nil
}
