package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"
)

func ServeLaunch(ctx context.Context, ln net.Listener, s *Sessions, publicHost string) error {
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
		go handleLaunch(ctx, conn, s, publicHost)
	}
}

func handleLaunch(ctx context.Context, conn net.Conn, s *Sessions, publicHost string) {
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(io.LimitReader(conn, 256))
	line, err := r.ReadString('\n')
	if err != nil {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	switch strings.TrimSpace(line) {
	case "login":
		if publicHost == "" {
			_, _ = fmt.Fprintln(conn, "error remote access is off; set web.listen and web.public_url")
			return
		}
		_, _ = fmt.Fprintf(conn, "token %s\n", s.MintLogin(publicHost))
		slog.Info("login token minted")
		return
	case "sessions":
		_ = json.NewEncoder(conn).Encode(s.List())
		return
	case "revoke-all":
		n := s.RevokeAll()
		_, _ = fmt.Fprintf(conn, "ok %d\n", n)
		slog.Info("all sessions revoked", "count", n)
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
	_, _ = io.Copy(io.Discard, conn)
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
