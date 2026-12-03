package main

import (
	"context"
	"errors"
	"flag"

	"github.com/Khaymah/vpswatch/internal/opener"
)

func cmdOpen(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	sshBin := fs.String("ssh", "ssh", "ssh client binary")
	remoteCmd := fs.String("remote-cmd", "vpswatch", "vpswatch binary on the server")
	socket := fs.String("remote-socket", "/run/vpswatch/web.sock", "web socket path on the server")
	stdio := fs.Bool("stdio", false, "skip unix socket forwarding and bridge each connection over ssh stdio")
	noBrowser := fs.Bool("no-browser", false, "print the URL instead of opening a browser")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return errors.New("open: missing [user@]host")
	}
	sshArgs := rest[1:]
	if len(sshArgs) > 0 && sshArgs[0] == "--" {
		sshArgs = sshArgs[1:]
	}
	return opener.Open(ctx, opener.Options{
		Target:       rest[0],
		SSH:          *sshBin,
		SSHArgs:      sshArgs,
		RemoteCmd:    *remoteCmd,
		RemoteSocket: *socket,
		Stdio:        *stdio,
		NoBrowser:    *noBrowser,
	})
}
