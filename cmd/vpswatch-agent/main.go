package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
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

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}
	if *socketPath != "" {
		cfg.Agent.SocketPath = *socketPath
	}
	if *procRoot != "" {
		cfg.Agent.ProcRoot = *procRoot
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, cfg)
	stop()
	if err != nil {
		slog.Error("agent stopped", "err", err)
		os.Exit(1)
	}
}
