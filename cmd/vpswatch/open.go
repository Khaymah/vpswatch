package main

import (
	"context"
	"errors"
	"flag"
	"os"
	"runtime"
	"time"

	"github.com/Khaymah/vpswatch/internal/opener"
	"github.com/Khaymah/vpswatch/internal/profile"
)

func cmdOpen(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	sshBin := fs.String("ssh", "ssh", "ssh client binary")
	remoteCmd := fs.String("remote-cmd", "vpswatch", "vpswatch binary on the server")
	socket := fs.String("remote-socket", "/run/vpswatch/web.sock", "web socket path on the server")
	stdio := fs.Bool("stdio", runtime.GOOS == "windows", "bridge each connection over ssh stdio instead of unix socket forwarding (default on Windows, whose OpenSSH cannot forward unix sockets)")
	noBrowser := fs.Bool("no-browser", false, "print the URL instead of opening a browser")
	if err := fs.Parse(args); err != nil {
		return err
	}
	go backgroundCLIUpdate(ctx, os.Stderr, time.Now())
	rest := fs.Args()
	target := ""
	if len(rest) > 0 {
		target = rest[0]
		rest = rest[1:]
	}
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	opts := opener.Options{SSH: *sshBin, SSHArgs: rest, RemoteCmd: *remoteCmd, RemoteSocket: *socket, Stdio: *stdio, NoBrowser: *noBrowser, CLI: openerCLI()}
	if book, s, ok := savedServer(target); ok {
		opts.Name = s.Name
		opts.Target = s.Target()
		opts.SSHArgs = append(s.SSHArgs(), rest...)
		opts.Stdio = opts.Stdio || s.Stdio
		opts.Servers = switchable(book, rest, *stdio)
		return opener.Open(ctx, opts)
	}
	if target == "" {
		return errors.New("open: no server saved yet. Run: vpswatch setup")
	}
	opts.Target = target
	return opener.Open(ctx, opts)
}

func savedServer(arg string) (profile.Book, profile.Server, bool) {
	path, err := profile.DefaultPath()
	if err != nil {
		return profile.Book{}, profile.Server{}, false
	}
	book, err := profile.Load(path)
	if err != nil {
		return profile.Book{}, profile.Server{}, false
	}
	s, ok := book.Resolve(arg)
	return book, s, ok
}

func switchable(book profile.Book, extra []string, stdio bool) []opener.Server {
	out := make([]opener.Server, 0, len(book.Servers))
	for _, s := range book.Servers {
		out = append(out, opener.Server{Name: s.Name, Target: s.Target(), SSHArgs: append(s.SSHArgs(), extra...), Stdio: stdio || s.Stdio})
	}
	return out
}

func openServer(ctx context.Context, s profile.Server, extra []string, noBrowser bool) error {
	stdio := runtime.GOOS == "windows"
	opts := opener.Options{Name: s.Name, Target: s.Target(), SSHArgs: append(s.SSHArgs(), extra...), Stdio: s.Stdio || stdio, NoBrowser: noBrowser, CLI: openerCLI()}
	if book, _, ok := savedServer(s.Name); ok {
		opts.Servers = switchable(book, extra, stdio)
	}
	return opener.Open(ctx, opts)
}
