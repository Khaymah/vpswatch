package collect

import (
	"fmt"
	"strconv"
	"strings"
)

type NetCounters struct {
	RxBytes uint64
	TxBytes uint64
}

var virtualIfacePrefixes = []string{"lo", "veth", "docker", "br-", "virbr", "cni", "flannel", "cali", "vxlan"}

func ReadNetDev(src Source) (NetCounters, error) {
	b, err := src.ReadFile("proc/net/dev")
	if err != nil {
		return NetCounters{}, fmt.Errorf("collect: read proc/net/dev: %w", err)
	}
	var c NetCounters
	for _, line := range strings.Split(string(b), "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if virtualIface(name) {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		rx, err1 := strconv.ParseUint(f[0], 10, 64)
		tx, err2 := strconv.ParseUint(f[8], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		c.RxBytes += rx
		c.TxBytes += tx
	}
	return c, nil
}

func virtualIface(name string) bool {
	for _, p := range virtualIfacePrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}
