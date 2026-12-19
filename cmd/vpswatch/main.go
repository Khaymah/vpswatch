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
  setup                            connect a server: asks its address, installs vpswatch there, saves it
  (no command)                     open the dashboard of the default server
  open [name | user@host]          open a saved server, or any server over SSH
  servers [remove|default NAME]    list, remove or pick the default saved server
  servers cost NAME AMOUNT [CUR]   monthly cost of a server, used to price each project
  overview [--html]                one list of problems across all saved servers

server:
  web                              serve the dashboard (unix socket, plus web.listen if set)
  login                            print a one-time login link (remote access modes)
  sessions [revoke]                list or revoke dashboard sessions
  status                           print agent status
  ignore [--days N] <insight id>   hide a problem you accept (no id: list what is ignored)
  report [--days N] [--csv]        share of each app and project over the period, and what happened
  summary                          one-line JSON summary (run by "overview" over SSH)
  launch --port N                  mint a launch token (run by "open" over SSH)
  bridge                           pipe stdio to the web socket (run by "open" over SSH)
  actions                          list the restart and reload actions allowed in /etc/vpswatch/actions.yaml
  act                              run one allowed action (started by vpswatch-act.socket, root only)

  update [--apply]                 laptop: check for a newer vpswatch; --apply installs it (also checked daily by open)
                                   server (root): check the release channel; --apply installs and restarts
  version                          print version
`

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		if _, _, ok := savedServer(""); !ok {
			fmt.Fprint(os.Stderr, usage)
			fmt.Fprintln(os.Stderr, "\nFirst time? Run: vpswatch setup")
			os.Exit(2)
		}
		args = []string{"open"}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := dispatch(ctx, args[0], args[1:])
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
	case "setup":
		return cmdSetup(ctx, args)
	case "servers":
		return cmdServers(ctx, args)
	case "web":
		return cmdWeb(ctx, args)
	case "status":
		return cmdStatus(ctx, args)
	case "ignore":
		return cmdIgnore(ctx, args)
	case "report":
		return cmdReport(ctx, args)
	case "summary":
		return cmdSummary(ctx, args)
	case "overview":
		return cmdOverview(ctx, args)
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
	case "actions":
		return cmdActions(ctx, args)
	case "act":
		return cmdAct(ctx, args)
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
