package opener

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var ErrNoToken = errors.New("opener: no launch token")

type Options struct {
	Target       string
	SSH          string
	SSHArgs      []string
	RemoteCmd    string
	RemoteSocket string
	Stdio        bool
	NoBrowser    bool
	Out          io.Writer
}

func (o *Options) defaults() {
	if o.SSH == "" {
		o.SSH = "ssh"
	}
	if o.RemoteCmd == "" {
		o.RemoteCmd = "vpswatch"
	}
	if o.RemoteSocket == "" {
		o.RemoteSocket = "/run/vpswatch/web.sock"
	}
	if o.Out == nil {
		o.Out = os.Stdout
	}
}

func Open(ctx context.Context, o Options) error {
	o.defaults()
	port, err := freePort()
	if err != nil {
		return err
	}
	if !o.Stdio {
		err := openTunnel(ctx, o, port)
		if !errors.Is(err, ErrNoToken) {
			return err
		}
		_, _ = fmt.Fprintln(o.Out, "unix socket forwarding failed, falling back to stdio bridge")
	}
	return openStdio(ctx, o, port)
}

func TunnelArgs(o Options, port int) []string {
	args := append([]string{}, o.SSHArgs...)
	args = append(args, "-T", "-o", "ExitOnForwardFailure=yes", "-L", fmt.Sprintf("127.0.0.1:%d:%s", port, o.RemoteSocket), o.Target)
	return append(args, launchCmd(o, port)...)
}

func launchCmd(o Options, port int) []string {
	return []string{o.RemoteCmd, "launch", "--port", strconv.Itoa(port)}
}

func openTunnel(ctx context.Context, o Options, port int) error {
	cmd := exec.CommandContext(ctx, o.SSH, TunnelArgs(o, port)...)
	return runLaunch(ctx, o, port, cmd, nil)
}

func openStdio(ctx context.Context, o Options, port int) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return fmt.Errorf("opener: listen: %w", err)
	}
	defer func() { _ = ln.Close() }()
	args := append(append([]string{}, o.SSHArgs...), "-T", o.Target)
	cmd := exec.CommandContext(ctx, o.SSH, append(args, launchCmd(o, port)...)...)
	return runLaunch(ctx, o, port, cmd, func() { go acceptBridges(ctx, o, ln) })
}

func runLaunch(ctx context.Context, o Options, port int, cmd *exec.Cmd, onToken func()) error {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("opener: %w", err)
	}
	defer func() { _ = stdin.Close() }()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("opener: %w", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("opener: start ssh: %w", err)
	}
	token, err := ReadToken(stdout, 60*time.Second)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	if onToken != nil {
		onToken()
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", port, token)
	_, _ = fmt.Fprintf(o.Out, "vpswatch is open at http://127.0.0.1:%d (Ctrl+C to close)\n", port)
	if !o.NoBrowser {
		if err := OpenBrowser(url); err != nil {
			_, _ = fmt.Fprintf(o.Out, "open this URL in your browser within 60s: %s\n", url)
		}
	} else {
		_, _ = fmt.Fprintf(o.Out, "open this URL within 60s: %s\n", url)
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("opener: ssh exited: %w", err)
	}
	return nil
}

func ReadToken(r io.Reader, timeout time.Duration) (string, error) {
	type result struct {
		token string
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := bufio.NewReader(r).ReadString('\n')
		if err != nil {
			ch <- result{err: fmt.Errorf("%w: %w", ErrNoToken, err)}
			return
		}
		f := strings.Fields(line)
		if len(f) != 2 || f[0] != "token" || len(f[1]) != 32 {
			ch <- result{err: fmt.Errorf("%w: unexpected %q", ErrNoToken, strings.TrimSpace(line))}
			return
		}
		ch <- result{token: f[1]}
	}()
	select {
	case res := <-ch:
		return res.token, res.err
	case <-time.After(timeout):
		return "", fmt.Errorf("%w: timed out", ErrNoToken)
	}
}

func acceptBridges(ctx context.Context, o Options, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go bridge(ctx, o, conn)
	}
}

func bridge(ctx context.Context, o Options, conn net.Conn) {
	defer func() { _ = conn.Close() }()
	args := append(append([]string{}, o.SSHArgs...), "-T", o.Target, o.RemoteCmd, "bridge")
	cmd := exec.CommandContext(ctx, o.SSH, args...)
	cmd.Stdin = conn
	cmd.Stdout = conn
	if err := cmd.Run(); err != nil && ctx.Err() == nil {
		slog.Debug("bridge ended", "err", err)
	}
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("opener: pick port: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}
