package netguard

import (
	"errors"
	"net"
	"net/netip"
	"syscall"
	"time"
)

var ErrPrivateAddress = errors.New("netguard: the address is not on the public internet")

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsValid() && ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !cgnat.Contains(ip)
}

func PublicAddr(address string) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !Public(ap.Addr()) {
		return ErrPrivateAddress
	}
	return nil
}

func Dialer(timeout time.Duration) *net.Dialer {
	return &net.Dialer{Timeout: timeout, Control: func(_, address string, _ syscall.RawConn) error { return PublicAddr(address) }}
}
