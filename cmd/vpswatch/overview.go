package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/opener"
	"github.com/Khaymah/vpswatch/internal/profile"
)

const (
	summaryTimeout = 25 * time.Second
	maxSummary     = 2 << 20
)

type serverRow struct {
	Server   profile.Server
	Summary  serverSummary
	Err      string
	Problems []model.Insight
}

func (r serverRow) Level() string {
	if r.Err != "" {
		return "unknown"
	}
	return r.Summary.Overview.Level.String()
}

func fetchSummary(ctx context.Context, ssh sshFunc, s profile.Server) serverRow {
	row := serverRow{Server: s}
	cctx, cancel := context.WithTimeout(ctx, summaryTimeout)
	defer cancel()
	out, err := ssh(cctx, false, nil, append(baseSSHArgs(s), "-o", "BatchMode=yes", "--", s.Target(), "vpswatch summary")...)
	switch {
	case err != nil:
		row.Err = "could not connect, or vpswatch on the server is older than this computer's"
		return row
	case len(out) > maxSummary:
		row.Err = "the server sent too much data"
		return row
	}
	if err := json.Unmarshal([]byte(out), &row.Summary); err != nil {
		row.Err = "the server answered with something that is not a summary"
		return row
	}
	for _, i := range row.Summary.Overview.Insights {
		if i.Severity != model.SeverityInfo {
			row.Problems = append(row.Problems, i)
		}
	}
	return row
}

func collectSummaries(ctx context.Context, ssh sshFunc, servers []profile.Server) []serverRow {
	rows := make([]serverRow, len(servers))
	var wg sync.WaitGroup
	for i, s := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows[i] = fetchSummary(ctx, ssh, s)
		}()
	}
	wg.Wait()
	rank := map[string]int{"critical": 0, "warning": 1, "unknown": 2, "normal": 3}
	sort.SliceStable(rows, func(i, j int) bool { return rank[rows[i].Level()] < rank[rows[j].Level()] })
	return rows
}

func clean(s string) string { return model.PlainText(s, 200) }

func printOverview(w io.Writer, rows []serverRow) {
	_, _ = fmt.Fprintf(w, "%-18s %-9s %8s %6s %6s %12s\n", "SERVER", "STATE", "PROBLEMS", "DISK", "MEM", "DISK FULL IN")
	for _, r := range rows {
		if r.Err != "" {
			_, _ = fmt.Fprintf(w, "%-18.18s %-9s %s\n", r.Server.Name, "unknown", r.Err)
			continue
		}
		c := r.Summary.Overview.Capacity
		full := "-"
		if c.HasForecast && c.DaysUntilFull > 0 {
			full = fmt.Sprintf("%.0f days", c.DaysUntilFull)
		}
		_, _ = fmt.Fprintf(w, "%-18.18s %-9s %8d %5.0f%% %5.0f%% %12s\n", r.Server.Name, r.Level(), len(r.Problems), c.UsedPct, c.MemUsedPct, full)
	}
	for _, r := range rows {
		if len(r.Problems) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(w, "\n%s:\n", r.Server.Name)
		for n, p := range r.Problems {
			if n == 5 {
				_, _ = fmt.Fprintf(w, "  … and %d more\n", len(r.Problems)-5)
				break
			}
			sev := "warning"
			if p.Severity == model.SeverityCritical {
				sev = "critical"
			}
			_, _ = fmt.Fprintf(w, "  [%s] %s\n", sev, clean(p.Title.EN))
		}
	}
	for _, r := range rows {
		if r.Server.MonthlyCost <= 0 || len(r.Summary.Projects) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(w, "\n%s costs %.2f %s a month; by project (share of CPU, memory and disk over 30 days):\n", r.Server.Name, r.Server.MonthlyCost, r.Server.Currency)
		for _, p := range r.Summary.Projects {
			name := clean(p.Name)
			if name == "" {
				name = "(no project)"
			}
			_, _ = fmt.Fprintf(w, "  %-24.24s %5.1f%%  %8.2f %s\n", name, p.SharePct, r.Server.MonthlyCost*p.SharePct/100, r.Server.Currency)
		}
	}
}

var overviewPage = template.Must(template.New("overview").Funcs(template.FuncMap{
	"cost": func(total, share float64) string { return fmt.Sprintf("%.2f", total*share/100) },
	"pct":  func(v float64) string { return fmt.Sprintf("%.0f%%", v) },
	"state": func(level string) string {
		return map[string]string{"critical": "يحتاج تدخلاً الآن", "warning": "يحتاج انتباهك", "normal": "يعمل بشكل جيد", "unknown": "لم نستطع الاتصال"}[level]
	},
	"sev": func(s string) string {
		return map[string]string{"critical": "عاجل", "warning": "تحذير"}[s]
	},
}).Parse(`<!doctype html>
<html lang="ar" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>vpswatch: كل السيرفرات</title>
<style>
body{margin:0;background:#0b0d12;color:#e6e8ef;font-family:system-ui,"Segoe UI",Tahoma,sans-serif;line-height:1.7}
main{max-width:960px;margin:0 auto;padding:24px 16px}
h1{font-weight:500;font-size:22px} h2{font-weight:500;font-size:18px;margin:0}
.card{background:#171a21;border:1px solid #2a2e37;border-radius:14px;padding:16px 20px;margin:14px 0;border-inline-start:4px solid #3fb950}
.card[data-level=warning]{border-inline-start-color:#d29922}.card[data-level=critical]{border-inline-start-color:#f85149}.card[data-level=unknown]{border-inline-start-color:#6e7681}
.muted{color:#9ca2ab;font-size:14px} .ltr{direction:ltr;unicode-bidi:isolate;display:inline-block}
ul{margin:8px 0;padding-inline-start:20px} table{border-collapse:collapse;width:100%;margin-top:8px} td,th{padding:6px 8px;border-bottom:1px solid #2a2e37;text-align:start;font-weight:400}
th{color:#9ca2ab;font-size:13px} .tag{font-size:12px;border:1px solid #2a2e37;border-radius:999px;padding:1px 10px;margin-inline-end:6px}
</style></head><body><main>
<h1>كل السيرفرات</h1>
<p class="muted">هذه الصفحة ملف على جهازك، جمعها vpswatch من كل سيرفر عبر SSH في <span class="ltr">{{.At}}</span>. شغّل <span class="ltr">vpswatch overview --html</span> لتحديثها.</p>
{{range .Rows}}<section class="card" data-level="{{.Level}}">
<h2><span class="ltr">{{.Server.Name}}</span> <span class="muted">{{state .Level}}</span></h2>
{{if .Err}}<p class="muted">لم نحصل على ملخص من هذا السيرفر. تأكد أنه يعمل وأن vpswatch عليه محدَّث.</p>{{else}}
<p>{{.Summary.Overview.Summary.AR}}</p>
<p class="muted">القرص <span class="ltr">{{pct .Summary.Overview.Capacity.UsedPct}}</span> · الذاكرة <span class="ltr">{{pct .Summary.Overview.Capacity.MemUsedPct}}</span>{{if .Summary.Overview.Capacity.HasForecast}}{{if gt .Summary.Overview.Capacity.DaysUntilFull 0.0}} · يمتلئ القرص خلال <span class="ltr">{{printf "%.0f" .Summary.Overview.Capacity.DaysUntilFull}}</span> يوماً{{end}}{{end}}</p>
{{if .Problems}}<ul>{{range .Problems}}<li><span class="tag">{{sev .Severity}}</span>{{.Title.AR}}</li>{{end}}</ul>{{end}}
{{if and (gt .Server.MonthlyCost 0.0) .Summary.Projects}}<table><thead><tr><th>المشروع</th><th>حصته من السيرفر</th><th>نصيبه من التكلفة الشهرية</th></tr></thead><tbody>
{{$cost := .Server.MonthlyCost}}{{$cur := .Server.Currency}}{{range .Summary.Projects}}<tr><td>{{if .Name}}{{.Name}}{{else}}بدون مشروع{{end}}</td><td class="ltr">{{pct .SharePct}}</td><td><span class="ltr">{{cost $cost .SharePct}} {{$cur}}</span></td></tr>{{end}}
</tbody></table>{{end}}
<p class="muted">لفتح لوحة هذا السيرفر: <span class="ltr">vpswatch open {{.Server.Name}}</span></p>{{end}}
</section>{{else}}<p>لا توجد سيرفرات محفوظة. شغّل <span class="ltr">vpswatch setup</span>.</p>{{end}}
</main></body></html>`))

func renderOverview(rows []serverRow, at time.Time) ([]byte, error) {
	var b bytes.Buffer
	err := overviewPage.Execute(&b, struct {
		Rows []serverRow
		At   string
	}{rows, at.Format("2006-01-02 15:04")})
	return b.Bytes(), err
}

func cmdOverview(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("overview", flag.ContinueOnError)
	html := fs.Bool("html", false, "write an Arabic page to a file on this computer and open it")
	noBrowser := fs.Bool("no-browser", false, "with --html: print the file path instead of opening it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	bookPath, err := profile.DefaultPath()
	if err != nil {
		return err
	}
	book, err := profile.Load(bookPath)
	if err != nil {
		return err
	}
	if len(book.Servers) == 0 {
		return errors.New("overview: no servers saved yet. Run: vpswatch setup")
	}
	rows := collectSummaries(ctx, realSSH, book.Servers)
	if !*html {
		printOverview(os.Stdout, rows)
		return nil
	}
	page, err := renderOverview(rows, time.Now())
	if err != nil {
		return err
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	file := filepath.Join(dir, "vpswatch", "overview.html")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(file, page, 0o600); err != nil {
		return err
	}
	if *noBrowser {
		fmt.Println(file)
		return nil
	}
	fmt.Println("opening", file)
	return opener.OpenBrowser("file://" + filepath.ToSlash(strings.TrimPrefix(file, "file://")))
}
