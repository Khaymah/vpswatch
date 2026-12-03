//go:build !unix

package applog

import (
	"errors"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func Errors(string, string, uint32) ([]model.LogErrorGroup, error) {
	return nil, errors.New("applog: not supported on this system")
}

func SiteErrors(string, string, time.Time) ([]model.LogErrorGroup, []model.HourCount, error) {
	return nil, nil, errors.New("applog: not supported on this system")
}

func PHPSlowLog(string, []string, time.Time) (model.PHPSlow, error) {
	return model.PHPSlow{}, errors.New("applog: not supported on this system")
}
