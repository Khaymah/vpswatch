package collect

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

func ReadLoadAvg(src Source) (model.LoadAvg, error) {
	b, err := src.ReadFile("proc/loadavg")
	if err != nil {
		return model.LoadAvg{}, fmt.Errorf("collect: read proc/loadavg: %w", err)
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return model.LoadAvg{}, fmt.Errorf("collect: parse proc/loadavg: %w", ErrBadFormat)
	}
	var v [3]float64
	for i := range v {
		v[i], _ = strconv.ParseFloat(f[i], 64)
	}
	return model.LoadAvg{Load1: v[0], Load5: v[1], Load15: v[2]}, nil
}
