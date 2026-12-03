package web

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
)

func ServeLaunch(ctx context.Context, ln net.Listener, s *Sessions) error {
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("web: accept launch: %w", err)
		}
		go handleLaunch(ctx, conn, s)
	}
}

func handleLaunch(ctx context.Context, conn net.Conn, s *Sessions) {
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	r := bufio.NewReader(conn)
	line, err := r.ReadString('\n')
	if err != nil {
		return
	}
	port, ok := parseLaunchLine(line)
	if !ok {
		_, _ = fmt.Fprintln(conn, "error bad request")
		return
	}
	token, launchID := s.Mint(LocalHost(port))
	if _, err := fmt.Fprintf(conn, "token %s\n", token); err != nil {
		s.Revoke(launchID)
		return
	}
	slog.Info("launch token minted", "launch_id", launchID, "port", port)
	_, _ = io.Copy(io.Discard, r)
	s.Revoke(launchID)
	slog.Info("launch closed, sessions revoked", "launch_id", launchID)
}

func parseLaunchLine(line string) (int, bool) {
	f := strings.Fields(line)
	if len(f) != 2 || f[0] != "launch" {
		return 0, false
	}
	port, err := strconv.Atoi(f[1])
	if err != nil || port < 1 || port > 65535 {
		return 0, false
	}
	return port, true
}

func LocalHost(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }
