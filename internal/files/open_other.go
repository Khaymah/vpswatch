//go:build !unix

package files

import (
	"errors"
	"os"
)

func openRegular(string) (*os.File, error) {
	return nil, errors.New("files: not supported on this system")
}
