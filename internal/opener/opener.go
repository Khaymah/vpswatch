package opener

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNoToken       = errors.New("opener: no launch token")
	ErrForwardFailed = errors.New("opener: unix socket forwarding does not reach the dashboard")
)

type Options struct {
	Target       string
	SSH          string
	SSHArgs      []string
	RemoteCmd    string
	RemoteSocket string
	Stdio        bool
	NoBrowser    bool
	Out          io.Writer
	Name         string
	Servers      []Server
	CLI          *CLI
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

type Server struct {
	Name    string
	Target  string
	SSHArgs []string
	Stdio   bool
}

func Open(ctx context.Context, o Options) error {
	o.defaults()
	if o.Target == "" || strings.HasPrefix(o.Target, "-") {
		return fmt.Errorf("opener: %q is not a server (expected user@host)", o.Target)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("opener: listen: %w", err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	s, err := startSession(ctx, o, port)
	if err != nil {
		return err
	}
	f := newFront(ctx, o, port, s)
	srv := &http.Server{Handler: f, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()
	url := fmt.Sprintf("%s/?t=%s", f.origin, s.token)
	_, _ = fmt.Fprintf(o.Out, "vpswatch is open at %s (Ctrl+C to close)\n", f.origin)
	if !o.NoBrowser {
		if err := OpenBrowser(url); err != nil {
			_, _ = fmt.Fprintf(o.Out, "open this URL in your browser within 60s: %s\n", url)
		}
	} else {
		_, _ = fmt.Fprintf(o.Out, "open this URL within 60s: %s\n", url)
	}
	return f.wait()
}

func startSession(ctx context.Context, o Options, port int) (*session, error) {
	if !o.Stdio {
		s, err := startTunnel(ctx, o, port)
		if !errors.Is(err, ErrNoToken) && !errors.Is(err, ErrForwardFailed) {
			return s, err
		}
		_, _ = fmt.Fprintln(o.Out, "unix socket forwarding failed, falling back to stdio bridge")
	}
	return startStdio(ctx, o, port)
}

func TunnelArgs(o Options, localPort, launchPort int) []string {
	args := append([]string{}, o.SSHArgs...)
	args = append(args, "-T", "-o", "ExitOnForwardFailure=yes", "-L", fmt.Sprintf("127.0.0.1:%d:%s", localPort, o.RemoteSocket), "--", o.Target)
	return append(args, launchCmd(o, launchPort)...)
}

func launchCmd(o Options, port int) []string {
	return []string{o.RemoteCmd, "launch", "--port", strconv.Itoa(port)}
}

func startTunnel(ctx context.Context, o Options, port int) (*session, error) {
	inner, err := freePort()
	if err != nil {
		return nil, err
	}
	addr := fmt.Sprintf("127.0.0.1:%d", inner)
	var d net.Dialer
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) { return d.DialContext(ctx, "tcp", addr) }
	return launch(ctx, o, TunnelArgs(o, inner, port), func(context.Context) dialFunc { return dial }, inner)
}

func startStdio(ctx context.Context, o Options, port int) (*session, error) {
	args := append(append([]string{}, o.SSHArgs...), "-T", "--", o.Target)
	return launch(ctx, o, append(args, launchCmd(o, port)...), func(sctx context.Context) dialFunc { return bridgeDialer(sctx, o) }, 0)
}

func launch(ctx context.Context, o Options, args []string, dialer func(context.Context) dialFunc, probePort int) (*session, error) {
	sctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(sctx, o.SSH, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("opener: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("opener: %w", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("opener: start ssh: %w", err)
	}
	fail := func(err error) (*session, error) {
		cancel()
		_ = cmd.Wait()
		return nil, err
	}
	token, err := ReadToken(stdout, 60*time.Second)
	if err != nil {
		return fail(err)
	}
	if probePort > 0 {
		if err := ProbeTunnel(probePort, 10*time.Second); err != nil {
			return fail(fmt.Errorf("%w: %w", ErrForwardFailed, err))
		}
	}
	s := newSession(token, dialer(sctx), func() {
		_ = stdin.Close()
		cancel()
	})
	go func() {
		err := cmd.Wait()
		if err != nil && sctx.Err() == nil {
			s.err = fmt.Errorf("opener: ssh exited: %w", err)
		}
		close(s.done)
	}()
	return s, nil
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

func bridgeDialer(ctx context.Context, o Options) dialFunc {
	args := append(append([]string{}, o.SSHArgs...), "-T", "--", o.Target, o.RemoteCmd, "bridge")
	return func(_ context.Context, _, _ string) (net.Conn, error) {
		local, remote := net.Pipe()
		cmd := exec.CommandContext(ctx, o.SSH, args...)
		cmd.Stdin = remote
		cmd.Stdout = remote
		cmd.WaitDelay = time.Second
		if err := cmd.Start(); err != nil {
			_ = local.Close()
			_ = remote.Close()
			return nil, fmt.Errorf("opener: start bridge: %w", err)
		}
		go func() {
			if err := cmd.Wait(); err != nil && ctx.Err() == nil {
				slog.Debug("bridge ended", "err", err)
			}
			_ = remote.Close()
		}()
		return local, nil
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

func ProbeTunnel(port int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		if last = probeOnce(port, time.Until(deadline)); last == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return last
}

func probeOnce(port int, timeout time.Duration) error {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(min(timeout, 5*time.Second)))
	if _, err := fmt.Fprintf(conn, "HEAD / HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nConnection: close\r\n\r\n", port); err != nil {
		return err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "HTTP/") {
		return fmt.Errorf("unexpected reply %q", strings.TrimSpace(line))
	}
	return nil
}
