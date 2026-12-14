package collect

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
)

func eachLine(b []byte, fn func(line string)) {
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		fn(sc.Text())
	}
}

func keyValues(b []byte, sep string) map[string]string {
	out := make(map[string]string)
	eachLine(b, func(line string) {
		k, v, ok := strings.Cut(line, sep)
		if !ok {
			return
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	})
	return out
}

func parseUint(s string) uint64 {
	v, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return v
}

func parseKB(s string) uint64 {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	return parseUint(f[0]) * 1024
}
