//go:build !unix

package applog

import (
	"errors"

	"github.com/Khaymah/vpswatch/internal/model"
)

func Errors(string, string, uint32) ([]model.LogErrorGroup, error) {
	return nil, errors.New("applog: not supported on this system")
}
