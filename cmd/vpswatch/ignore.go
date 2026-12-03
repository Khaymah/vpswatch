package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Khaymah/vpswatch/internal/ipc"
)

type ignoreEntry struct {
	ID    string    `json:"id"`
	Until time.Time `json:"until"`
	Note  string    `json:"note"`
}

type ignoreResult struct {
	Settings struct {
		Insights struct {
			Ignored []ignoreEntry `json:"ignored"`
		} `json:"insights"`
	} `json:"settings"`
}

func printIgnored(list []ignoreEntry) {
	if len(list) == 0 {
		fmt.Println("nothing is ignored")
		return
	}
	for _, ig := range list {
		until := "forever"
		if !ig.Until.IsZero() {
			until = "until " + ig.Until.Local().Format("2006-01-02")
		}
		fmt.Printf("%-40s %s  %s\n", ig.ID, until, ig.Note)
	}
}

func cmdIgnore(ctx context.Context, args []string) error {
	days := 0
	note := ""
	remove := false
	var set *flag.FlagSet
	cfg, err := parseWithConfig("ignore", args, func(fs *flag.FlagSet) {
		set = fs
		fs.IntVar(&days, "days", 0, "stop ignoring after this many days (0 = until removed)")
		fs.StringVar(&note, "note", "", "why it is ignored")
		fs.BoolVar(&remove, "remove", false, "stop ignoring this insight")
	})
	if err != nil {
		return err
	}
	client := ipc.NewClient(cfg.Agent.SocketPath)
	var out ignoreResult
	id := set.Arg(0)
	if id == "" {
		if err := client.Call(ctx, ipc.MethodSettingsGet, nil, &out); err != nil {
			return fmt.Errorf("ignore: agent unreachable: %w", err)
		}
		printIgnored(out.Settings.Insights.Ignored)
		fmt.Fprintln(os.Stderr, "\nusage: vpswatch ignore [--days N] [--note TEXT] [--remove] <insight id>   (ids are under \"technical details\" of each problem)")
		return nil
	}
	err = client.Call(ctx, ipc.MethodInsightIgnore, map[string]any{"id": id, "days": days, "note": note, "remove": remove, "actor": "cli"}, &out)
	if errors.Is(err, ipc.ErrInvalid) {
		return fmt.Errorf("ignore: %w", err)
	}
	if err != nil {
		return fmt.Errorf("ignore: agent unreachable: %w", err)
	}
	printIgnored(out.Settings.Insights.Ignored)
	return nil
}
