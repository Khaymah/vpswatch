package collect

import "github.com/prometheus/procfs"

func readProcCgroup(p procfs.Proc) string {
	cgs, err := p.Cgroups()
	if err != nil {
		return ""
	}
	for _, cg := range cgs {
		if cg.HierarchyID == 0 {
			return cg.Path
		}
	}
	return ""
}
