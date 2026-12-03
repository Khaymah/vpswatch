//go:build linux

package collect

import "syscall"

func SysStatFS(path string) (FSStats, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return FSStats{}, err
	}
	bs := uint64(st.Bsize)
	return FSStats{BlockSize: bs, Blocks: st.Blocks, BlocksFree: st.Bfree, BlocksAvail: st.Bavail, Files: st.Files, FilesFree: st.Ffree}, nil
}
