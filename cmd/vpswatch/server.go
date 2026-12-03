package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"strings"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/web"
)

func parseWithConfig(name string, args []string, extra func(*flag.FlagSet)) (config.Config, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	path := fs.String("config", config.Path(), "path to config.yaml (env VPSWATCH_CONFIG)")
	if extra != nil {
		extra(fs)
	}
	if err := fs.Parse(args); err != nil {
		return config.Config{}, err
	}
	return config.Load(*path)
}

func cmdWeb(ctx context.Context, args []string) error {
	cfg, err := parseWithConfig("web", args, nil)
	if err != nil {
		return err
	}
	sessions := web.NewSessions(cfg.Web.TokenTTL, cfg.Web.SessionIdle).WithRemote(cfg.Web.LoginTTL, cfg.Web.RemoteSessionIdle, cfg.Web.SessionMax)
	ln, err := ipc.ListenUnix(cfg.Web.SocketPath, 0o660, groupIfExists(cfg.Web.SocketGroup))
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(cfg.Web.SocketPath) }()
	launchLn, err := ipc.ListenUnix(cfg.Web.LaunchSocketPath, 0o660, groupIfExists(cfg.Web.SocketGroup))
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(cfg.Web.LaunchSocketPath) }()
	go func() { _ = web.ServeLaunch(ctx, launchLn, sessions, publicHost(cfg)) }()
	fmt.Fprintf(os.Stderr, "vpswatch web listening on %s\n", cfg.Web.SocketPath)
	srv := web.New(ipc.NewClient(cfg.Agent.SocketPath), sessions)
	errc := make(chan error, 2)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { errc <- srv.Serve(ctx, ln) }()
	if cfg.Web.Remote() {
		go func() { errc <- serveRemote(ctx, cfg, srv) }()
	}
	err = <-errc
	cancel()
	return err
}

func cmdLaunch(ctx context.Context, args []string) error {
	var port int
	cfg, err := parseWithConfig("launch", args, func(fs *flag.FlagSet) { fs.IntVar(&port, "port", 0, "local port on the laptop") })
	if err != nil {
		return err
	}
	if port < 1 || port > 65535 {
		return errors.New("launch: --port is required")
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", cfg.Web.LaunchSocketPath)
	if err != nil {
		return fmt.Errorf("launch: is vpswatch-web running and are you in the vpswatch group? %w", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := fmt.Fprintf(conn, "launch %d\n", port); err != nil {
		return fmt.Errorf("launch: %w", err)
	}
	r := bufio.NewReader(conn)
	line, err := r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("launch: read token: %w", err)
	}
	if !strings.HasPrefix(line, "token ") {
		return fmt.Errorf("launch: %s", strings.TrimSpace(line))
	}
	if _, err := os.Stdout.WriteString(line); err != nil {
		return err
	}
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); done <- struct{}{} }()
	go func() { _, _ = io.Copy(io.Discard, r); done <- struct{}{} }()
	select {
	case <-ctx.Done():
	case <-done:
	}
	return nil
}

func cmdBridge(ctx context.Context, args []string) error {
	cfg, err := parseWithConfig("bridge", args, nil)
	if err != nil {
		return err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", cfg.Web.SocketPath)
	if err != nil {
		return fmt.Errorf("bridge: %w", err)
	}
	defer func() { _ = conn.Close() }()
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(conn, os.Stdin)
		if uc, ok := conn.(*net.UnixConn); ok {
			_ = uc.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() { _, _ = io.Copy(os.Stdout, conn); done <- struct{}{} }()
	select {
	case <-ctx.Done():
	case <-done:
	}
	return nil
}

func cmdStatus(ctx context.Context, args []string) error {
	cfg, err := parseWithConfig("status", args, nil)
	if err != nil {
		return err
	}
	var st map[string]any
	if err := ipc.NewClient(cfg.Agent.SocketPath).Call(ctx, ipc.MethodAgentStatus, nil, &st); err != nil {
		return fmt.Errorf("status: agent unreachable: %w", err)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(st)
}

func groupIfExists(name string) string {
	if name == "" {
		return ""
	}
	if _, err := lookupGroup(name); err != nil {
		fmt.Fprintf(os.Stderr, "group %s missing, keeping default group\n", name)
		return ""
	}
	return name
}

var lookupGroup = user.LookupGroup
