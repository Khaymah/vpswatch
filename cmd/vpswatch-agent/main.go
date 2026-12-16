package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Khaymah/vpswatch/internal/config"
)

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	configPath := flag.String("config", config.Path(), "path to config.yaml (env VPSWATCH_CONFIG)")
	socketPath := flag.String("socket-path", "", "override agent.socket_path")
	procRoot := flag.String("proc-root", "", "override agent.proc_root")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	base, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}
	cfg, overlayErr, err := config.LoadWithSettings(*configPath)
	if err != nil {
		slog.Error("load settings", "err", err)
		os.Exit(1)
	}
	if overlayErr != nil {
		slog.Error("dashboard settings were not applied; the server config file is used instead", "err", overlayErr)
	}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "ANTHROPIC_") {
			_ = os.Unsetenv(name)
		}
	}
	for _, c := range []*config.Config{&base, &cfg} {
		if *socketPath != "" {
			c.Agent.SocketPath = *socketPath
		}
		if *procRoot != "" {
			c.Agent.ProcRoot = *procRoot
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go profileOnSignal(ctx, cfg.Agent.StateDir)
	err = run(ctx, cfg, base)
	stop()
	if err != nil {
		slog.Error("agent stopped", "err", err)
		os.Exit(1)
	}
}
