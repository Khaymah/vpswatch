//go:build !linux

package collect

import "errors"

func SysStatFS(string) (FSStats, error) {
	return FSStats{}, errors.New("collect: statfs not supported")
}
