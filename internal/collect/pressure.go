package collect

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

func ReadPressure(src Source) (model.PressureSet, error) {
	var ps model.PressureSet
	for name, dst := range map[string]*model.Pressure{"cpu": &ps.CPU, "memory": &ps.Memory, "io": &ps.IO} {
		p, err := readPressureFile(src, "proc/pressure/"+name)
		if err != nil {
			return model.PressureSet{}, err
		}
		*dst = p
	}
	return ps, nil
}

func readPressureFile(src Source, name string) (model.Pressure, error) {
	b, err := src.ReadFile(name)
	if err != nil {
		return model.Pressure{}, fmt.Errorf("collect: read %s: %w", name, err)
	}
	var p model.Pressure
	eachLine(b, func(line string) {
		f := strings.Fields(line)
		if len(f) < 5 {
			return
		}
		kv := make(map[string]string, 4)
		for _, field := range f[1:] {
			if k, v, ok := strings.Cut(field, "="); ok {
				kv[k] = v
			}
		}
		a10, _ := strconv.ParseFloat(kv["avg10"], 64)
		a60, _ := strconv.ParseFloat(kv["avg60"], 64)
		a300, _ := strconv.ParseFloat(kv["avg300"], 64)
		total := parseUint(kv["total"])
		switch f[0] {
		case "some":
			p.SomeAvg10Pct, p.SomeAvg60Pct, p.SomeAvg300Pct, p.SomeTotalUsec = a10, a60, a300, total
		case "full":
			p.FullAvg10Pct, p.FullAvg60Pct, p.FullAvg300Pct, p.FullTotalUsec = a10, a60, a300, total
		}
	})
	return p, nil
}
