//go:build !linux

package watch

import "context"

func (w Watcher) listen(context.Context, func(string, string)) error { return ErrUnsupported }
