package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"syscall"
	"time"
)

const profileFor = 5 * time.Minute

func profileOnSignal(ctx context.Context, dir string) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGUSR1)
	defer signal.Stop(sig)
	for {
		select {
		case <-ctx.Done():
			return
		case <-sig:
			if dir == "" {
				slog.Warn("profile skipped: agent.state_dir is empty")
				continue
			}
			slog.Info("profile started", "dir", dir, "duration_s", int(profileFor.Seconds()))
			cpu, heap, err := writeProfiles(ctx, dir, time.Now(), profileFor)
			if err != nil {
				slog.Warn("profile failed", "err", err)
				continue
			}
			slog.Info("profile done", "cpu", cpu, "heap", heap)
		}
	}
}

func writeProfiles(ctx context.Context, dir string, now time.Time, d time.Duration) (cpuPath, heapPath string, err error) {
	stamp := now.UTC().Format("20060102-150405")
	cpuPath = filepath.Join(dir, "cpu-"+stamp+".pprof")
	heapPath = filepath.Join(dir, "heap-"+stamp+".pprof")
	f, err := os.OpenFile(cpuPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return "", "", err
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		_ = f.Close()
		_ = os.Remove(cpuPath)
		return "", "", fmt.Errorf("start cpu profile: %w", err)
	}
	t := time.NewTimer(d)
	select {
	case <-ctx.Done():
	case <-t.C:
	}
	t.Stop()
	pprof.StopCPUProfile()
	if err := f.Close(); err != nil {
		return "", "", err
	}
	h, err := os.OpenFile(heapPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return cpuPath, "", err
	}
	runtime.GC()
	err = errors.Join(pprof.Lookup("heap").WriteTo(h, 0), h.Close())
	return cpuPath, heapPath, err
}
