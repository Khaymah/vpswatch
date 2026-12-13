package collect

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/prometheus/procfs"
)

const tcpListen = 0x0A

// shortcut: procfs parses every TCP line, scan for state 0A directly if connections reach tens of thousands
func (s Source) readListenInodes() (map[uint64]uint16, error) {
	out := map[uint64]uint16{}
	for _, read := range []func() (procfs.NetTCP, error){s.proc.NetTCP, s.proc.NetTCP6} {
		lines, err := read()
		if isGone(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("collect: read net tcp: %w", err)
		}
		for _, l := range lines {
			if l.St == tcpListen && l.Inode != 0 {
				out[l.Inode] = uint16(l.LocalPort)
			}
		}
	}
	return out, nil
}

type procFDs struct {
	Count int
	Ports []uint16
	OK    bool
}

func readProcFDs(p procfs.Proc, listen map[uint64]uint16) procFDs {
	targets, err := p.FileDescriptorTargets()
	if err != nil {
		return procFDs{}
	}
	var ports []uint16
	for _, t := range targets {
		port, ok := listen[socketInode(t)]
		if ok && !slices.Contains(ports, port) {
			ports = append(ports, port)
		}
	}
	slices.Sort(ports)
	return procFDs{Count: len(targets), Ports: ports, OK: true}
}

func socketInode(target string) uint64 {
	rest, ok := strings.CutPrefix(target, "socket:[")
	if !ok {
		return 0
	}
	n, err := strconv.ParseUint(strings.TrimSuffix(rest, "]"), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
