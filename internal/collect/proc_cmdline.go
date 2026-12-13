package collect

import "github.com/prometheus/procfs"

type procIdentity struct {
	Exe     string
	Cmdline []string
}

func readProcIdentity(p procfs.Proc) procIdentity {
	var id procIdentity
	if exe, err := p.Executable(); err == nil {
		id.Exe = exe
	}
	if cmd, err := p.CmdLine(); err == nil && len(cmd) > 0 {
		id.Cmdline = cmd
	}
	return id
}
