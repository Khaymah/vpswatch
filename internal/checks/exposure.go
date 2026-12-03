package checks

import (
	"encoding/hex"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/inventory"
	"github.com/Khaymah/vpswatch/internal/netguard"
)

type Listen struct {
	Addr     netip.Addr
	Port     uint16
	Wildcard bool
	Public   bool
}

func decodeAddr(h string) (netip.Addr, bool) {
	raw, err := hex.DecodeString(h)
	if err != nil {
		return netip.Addr{}, false
	}
	switch len(raw) {
	case 4:
		return netip.AddrFrom4([4]byte{raw[3], raw[2], raw[1], raw[0]}), true
	case 16:
		var b [16]byte
		for w := 0; w < 4; w++ {
			b[w*4], b[w*4+1], b[w*4+2], b[w*4+3] = raw[w*4+3], raw[w*4+2], raw[w*4+1], raw[w*4]
		}
		return netip.AddrFrom16(b).Unmap(), true
	}
	return netip.Addr{}, false
}

func Listening(fsys inventory.FS) []Listen {
	seen := map[string]bool{}
	var out []Listen
	for _, name := range []string{"proc/net/tcp", "proc/net/tcp6"} {
		b, err := fsys.ReadFile(name)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 4 || f[3] != "0A" {
				continue
			}
			addrHex, portHex, ok := strings.Cut(f[1], ":")
			if !ok {
				continue
			}
			port, err := strconv.ParseUint(portHex, 16, 16)
			addr, okAddr := decodeAddr(addrHex)
			if err != nil || !okAddr || port == 0 {
				continue
			}
			key := addr.String() + ":" + portHex
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, Listen{Addr: addr, Port: uint16(port), Wildcard: addr.IsUnspecified(), Public: addr.IsUnspecified() || netguard.Public(addr)})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Addr.Less(out[j].Addr)
	})
	return out
}
