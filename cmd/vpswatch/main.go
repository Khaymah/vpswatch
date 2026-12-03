package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

var version = "dev"

const usage = `usage: vpswatch <command> [flags]

laptop:
  open [user@]host [-- ssh-args]   open the dashboard over SSH

server:
  web                              serve the dashboard (unix socket, plus web.listen if set)
  login                            print a one-time login link (remote access modes)
  sessions [revoke]                list or revoke dashboard sessions
  status                           print agent status
  launch --port N                  mint a launch token (run by "open" over SSH)
  bridge                           pipe stdio to the web socket (run by "open" over SSH)

  update [--apply]                 check the release channel; --apply installs and restarts (root)
  version                          print version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := dispatch(ctx, os.Args[1], os.Args[2:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vpswatch:", err)
		os.Exit(1)
	}
}

func dispatch(ctx context.Context, cmd string, args []string) error {
	switch cmd {
	case "open":
		return cmdOpen(ctx, args)
	case "web":
		return cmdWeb(ctx, args)
	case "status":
		return cmdStatus(ctx, args)
	case "login":
		return cmdLogin(ctx, args)
	case "sessions":
		return cmdSessions(ctx, args)
	case "launch":
		return cmdLaunch(ctx, args)
	case "bridge":
		return cmdBridge(ctx, args)
	case "update":
		return cmdUpdate(ctx, args)
	case "version", "--version", "-version":
		fmt.Println(version)
		return nil
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	}
	fmt.Fprint(os.Stderr, usage)
	return fmt.Errorf("unknown command %q", cmd)
}
