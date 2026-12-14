package collect

import (
	"fmt"
	"strconv"
	"strings"
)

type Listener struct {
	Proto string
	Port  uint16
	Inode uint64
}

func ReadListeners(src Source) ([]Listener, error) {
	var out []Listener
	seen := 0
	for _, proto := range []string{"tcp", "tcp6", "udp", "udp6"} {
		b, err := src.ReadFile("proc/net/" + proto)
		if err != nil {
			continue
		}
		seen++
		want := "0A"
		if strings.HasPrefix(proto, "udp") {
			want = "07"
		}
		eachLine(b, func(line string) {
			f := strings.Fields(line)
			if len(f) < 10 || f[3] != want {
				return
			}
			_, portHex, ok := strings.Cut(f[1], ":")
			if !ok {
				return
			}
			port, err := strconv.ParseUint(portHex, 16, 16)
			if err != nil || port == 0 {
				return
			}
			inode := parseUint(f[9])
			if inode == 0 {
				return
			}
			out = append(out, Listener{Proto: strings.TrimSuffix(proto, "6"), Port: uint16(port), Inode: inode})
		})
	}
	if seen == 0 {
		return nil, fmt.Errorf("collect: read proc/net: %w", ErrBadFormat)
	}
	return out, nil
}

func SocketInodes(src Source, pid int32) ([]uint64, error) {
	dir := procPath(pid, "fd")
	entries, err := src.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("collect: list %s: %w", dir, err)
	}
	var out []uint64
	for _, e := range entries {
		target, err := src.Readlink(dir + "/" + e.Name())
		if err != nil {
			continue
		}
		if rest, ok := strings.CutPrefix(target, "socket:["); ok {
			out = append(out, parseUint(strings.TrimSuffix(rest, "]")))
		}
	}
	return out, nil
}
