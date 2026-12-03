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

	base, err := config.Load(*configPath)
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}
	cfg, err := config.LoadWithSettings(*configPath)
	if err != nil {
		slog.Error("load settings", "err", err)
		os.Exit(1)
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
	err = run(ctx, cfg, base)
	stop()
	if err != nil {
		slog.Error("agent stopped", "err", err)
		os.Exit(1)
	}
}
