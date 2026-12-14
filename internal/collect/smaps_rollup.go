package collect

import "fmt"

func ReadPSS(src Source, pid int32) (uint64, error) {
	name := procPath(pid, "smaps_rollup")
	b, err := src.ReadFile(name)
	if err != nil {
		return 0, fmt.Errorf("collect: read %s: %w", name, err)
	}
	return parseKB(keyValues(b, ":")["Pss"]), nil
}
