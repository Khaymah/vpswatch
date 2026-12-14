package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

type serverSummary struct {
	Version  string           `json:"version"`
	Hostname string           `json:"hostname"`
	Overview model.Overview   `json:"overview"`
	Projects []model.ShareRow `json:"projects"`
}

func cmdReport(ctx context.Context, args []string) error {
	days := 30
	csv := false
	asJSON := false
	cfg, err := parseWithConfig("report", args, func(fs *flag.FlagSet) {
		fs.IntVar(&days, "days", 30, "how many days back (1 to 90)")
		fs.BoolVar(&csv, "csv", false, "print CSV (apps and projects)")
		fs.BoolVar(&asJSON, "json", false, "print JSON")
	})
	if err != nil {
		return err
	}
	if days < 1 || days > 90 {
		return fmt.Errorf("report: --days must be between 1 and 90")
	}
	client := ipc.NewClient(cfg.Agent.SocketPath)
	if csv {
		var body string
		if err := client.Call(ctx, ipc.MethodReportCSV, map[string]int{"days": days}, &body); err != nil {
			return fmt.Errorf("report: agent unreachable: %w", err)
		}
		fmt.Print(body)
		return nil
	}
	var r model.Report
	if err := client.Call(ctx, ipc.MethodReportGet, map[string]int{"days": days}, &r); err != nil {
		return fmt.Errorf("report: agent unreachable: %w", err)
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	fmt.Println(r.Summary.EN)
	fmt.Printf("\n%-28s %-16s %7s %7s %7s %9s %7s\n", "APP", "PROJECT", "CPU%", "MEM%", "DISK%", "REQUESTS", "SHARE%")
	for _, a := range r.Apps {
		fmt.Printf("%-28.28s %-16.16s %7.1f %7.1f %7.1f %9d %7.1f\n", a.Name, a.Project, a.CPUSharePct, a.MemSharePct, a.DiskSharePct, a.Requests, a.SharePct)
	}
	if len(r.Projects) > 1 {
		fmt.Printf("\n%-28s %5s %7s\n", "PROJECT", "APPS", "SHARE%")
		for _, p := range r.Projects {
			name := p.Name
			if name == "" {
				name = "(no project)"
			}
			fmt.Printf("%-28.28s %5d %7.1f\n", name, p.Apps, p.SharePct)
		}
	}
	for title, lines := range map[string][]model.Text{"What happened": r.Happened, "What ended": r.Fixed, "What needs you next": r.Next} {
		if len(lines) == 0 {
			continue
		}
		fmt.Println("\n" + title + ":")
		for _, l := range lines {
			fmt.Println("  - " + l.EN)
		}
	}
	return nil
}

func cmdSummary(ctx context.Context, args []string) error {
	cfg, err := parseWithConfig("summary", args, nil)
	if err != nil {
		return err
	}
	client := ipc.NewClient(cfg.Agent.SocketPath)
	var st struct {
		Version  string `json:"version"`
		Hostname string `json:"hostname"`
	}
	if err := client.Call(ctx, ipc.MethodAgentStatus, nil, &st); err != nil {
		return fmt.Errorf("summary: agent unreachable: %w", err)
	}
	out := serverSummary{Version: st.Version, Hostname: st.Hostname}
	if err := client.Call(ctx, ipc.MethodOverviewGet, nil, &out.Overview); err != nil {
		return fmt.Errorf("summary: %w", err)
	}
	var r model.Report
	if err := client.Call(ctx, ipc.MethodReportGet, map[string]int{"days": 30}, &r); err == nil {
		out.Projects = r.Projects
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
