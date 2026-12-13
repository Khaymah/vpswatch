package collect

import (
	"fmt"

	"github.com/Khaymah/vpswatch/internal/model"
)

func (s Source) readLoadAvg() (model.LoadAvg, error) {
	l, err := s.proc.LoadAvg()
	if err != nil {
		return model.LoadAvg{}, fmt.Errorf("collect: read loadavg: %w", err)
	}
	return model.LoadAvg{Load1: l.Load1, Load5: l.Load5, Load15: l.Load15}, nil
}
