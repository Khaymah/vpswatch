//go:build !linux

package main

import (
	"context"
	"errors"
)

func cmdAct(context.Context, []string) error {
	return errors.New("act: only on a Linux server")
}

func cmdActions(context.Context, []string) error {
	return errors.New("actions: only on a Linux server")
}
