package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/user"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/act"
)

func cmdAct(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("act", flag.ContinueOnError)
	cfgPath := fs.String("config", "/etc/vpswatch/config.yaml", "config file")
	agentUser := fs.String("agent-user", "vpswatch", "the only account allowed to connect")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if os.Getuid() != 0 {
		return errors.New("act: runs as root from vpswatch-act.socket")
	}
	u, err := user.Lookup(*agentUser)
	if err != nil {
		return fmt.Errorf("act: %w", err)
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil || uid == 0 {
		return fmt.Errorf("act: bad agent uid %q", u.Uid)
	}
	f := os.NewFile(0, "socket")
	c, err := net.FileConn(f)
	_ = f.Close()
	if err != nil {
		return fmt.Errorf("act: stdin is not a socket: %w", err)
	}
	conn, ok := c.(*net.UnixConn)
	if !ok {
		_ = c.Close()
		return errors.New("act: stdin is not a unix socket")
	}
	ex := &act.Executor{
		Allowlist: func() (act.Allowlist, error) { return act.Load(act.DefaultPath) },
		Config:    *cfgPath,
		StateDir:  "/var/lib/vpswatch-act",
		AgentUID:  uint32(uid),
		Now:       time.Now,
		Check:     act.SystemCheck,
		Run:       act.SystemRun,
		Log:       os.Stderr,
	}
	return ex.Serve(ctx, conn)
}

func cmdActions(_ context.Context, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: vpswatch actions")
	}
	l, err := act.Load(act.DefaultPath)
	if errors.Is(err, act.ErrMissing) {
		fmt.Printf("no actions: %s does not exist, so nothing can run\n", act.DefaultPath)
		return nil
	}
	if err != nil {
		return err
	}
	if len(l.Actions) == 0 {
		fmt.Println("no actions listed")
	}
	for _, a := range l.Actions {
		var steps []string
		for _, s := range a.Steps() {
			steps = append(steps, strings.Join(s, " "))
		}
		as := ""
		if a.User != "" {
			as = " (as " + a.User + ")"
		}
		fmt.Printf("%-20s %s%s\n", a.ID, strings.Join(steps, " && "), as)
	}
	if l.AllowWithListener {
		fmt.Println("allow_with_listener: actions also run while web.listen is set")
	}
	return nil
}
