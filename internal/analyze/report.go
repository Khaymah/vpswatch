package analyze

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type AppAverage struct {
	AvgCPUPct    float64
	AvgAnonBytes float64
	Samples      int
}

type ReportInput struct {
	Now      time.Time
	Days     int
	Host     string
	Apps     []model.App
	Averages map[string]AppAverage
	Traffic  map[string]int
	Audit    model.FileAudit
	Projects map[string]string
	Events   map[string]int
	Overview model.Overview
}

func share(part, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return part * 100 / total
}

func finishShares(rows []model.ShareRow) {
	var cpu, mem, disk, req float64
	for _, r := range rows {
		cpu, mem, disk, req = cpu+r.AvgCPUPct, mem+float64(r.AvgMemBytes), disk+float64(r.DiskBytes), req+float64(r.Requests)
	}
	for i := range rows {
		r := &rows[i]
		r.CPUSharePct, r.MemSharePct = share(r.AvgCPUPct, cpu), share(float64(r.AvgMemBytes), mem)
		r.DiskSharePct, r.TrafficSharePct = share(float64(r.DiskBytes), disk), share(float64(r.Requests), req)
		parts, n := 0.0, 0.0
		for _, v := range []struct{ share, total float64 }{{r.CPUSharePct, cpu}, {r.MemSharePct, mem}, {r.DiskSharePct, disk}} {
			if v.total > 0 {
				parts, n = parts+v.share, n+1
			}
		}
		if n > 0 {
			r.SharePct = parts / n
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].SharePct != rows[j].SharePct {
			return rows[i].SharePct > rows[j].SharePct
		}
		return rows[i].Name < rows[j].Name
	})
}

type eventLine struct {
	kind       string
	ar         func(n int) string
	enOne, enN string
}

func arTimes(n int) string {
	return arCount(n, "مرة واحدة", "مرتين", "مرات", "مرة")
}

func arSpikes(n int) string {
	return arCount(n, "ارتفاع واحد", "ارتفاعان", "ارتفاعات", "ارتفاعاً")
}

func arProblems(n int) string {
	return arCount(n, "مشكلة واحدة", "مشكلتان", "مشاكل", "مشكلة")
}

var happenedLines = []eventLine{
	{model.EventIncidentOpened, func(n int) string { return arSpikes(n) + " في استهلاك المعالج" }, "1 CPU spike", "%d CPU spikes"},
	{model.EventUnitFailed, func(n int) string { return "فشلت الخدمات " + arTimes(n) }, "1 service failure", "%d service failures"},
	{model.EventAppRestarted, func(n int) string { return "أُعيد تشغيل التطبيقات " + arTimes(n) }, "1 app restart", "%d app restarts"},
	{model.EventAppDeployed, func(n int) string { return "نُشرت نسخ جديدة " + arTimes(n) }, "1 deploy", "%d deploys"},
	{model.EventPackagesChanged, func(n int) string { return "تغيّرت حزم النظام " + arTimes(n) }, "system packages changed once", "system packages changed %d times"},
	{model.EventFindingOpened, func(n int) string { return "ظهرت " + arProblems(n) }, "1 problem appeared", "%d problems appeared"},
	{model.EventActionRun, func(n int) string { return "نُفّذت إجراءات من vpswatch " + arTimes(n) }, "1 action run from vpswatch", "%d actions run from vpswatch"},
}

func countText(n int, l eventLine) model.Text {
	if n == 1 {
		return model.Text{AR: l.ar(n), EN: l.enOne}
	}
	return model.Text{AR: l.ar(n), EN: fmt.Sprintf(l.enN, n)}
}

func Report(in ReportInput) model.Report {
	if in.Days < 1 {
		in.Days = 30
	}
	r := model.Report{From: in.Now.Add(-time.Duration(in.Days) * 24 * time.Hour), To: in.Now, Days: in.Days, Host: in.Host,
		Apps: []model.ShareRow{}, Projects: []model.ShareRow{}, Happened: []model.Text{}, Fixed: []model.Text{}, Next: []model.Text{}}
	byProject := map[string]*model.ShareRow{}
	for _, a := range in.Apps {
		if a.System {
			continue
		}
		row := model.ShareRow{ID: a.ID, Name: a.Name, Project: in.Projects[a.ID], Apps: 1}
		samples := 0
		for _, k := range a.GroupKeys {
			avg := in.Averages[k]
			row.AvgCPUPct += avg.AvgCPUPct
			row.AvgMemBytes += uint64(avg.AvgAnonBytes)
			samples += avg.Samples
		}
		if samples > 0 {
			r.HasHistory = true
		}
		row.DiskBytes = appDisk(a, in.Audit).TotalBytes
		for _, d := range a.Domains {
			row.Requests += in.Traffic[d.File]
		}
		r.Apps = append(r.Apps, row)
		p, ok := byProject[row.Project]
		if !ok {
			p = &model.ShareRow{ID: row.Project, Name: row.Project, Project: row.Project}
			byProject[row.Project] = p
		}
		p.Apps++
		p.AvgCPUPct, p.AvgMemBytes, p.DiskBytes, p.Requests = p.AvgCPUPct+row.AvgCPUPct, p.AvgMemBytes+row.AvgMemBytes, p.DiskBytes+row.DiskBytes, p.Requests+row.Requests
	}
	finishShares(r.Apps)
	for _, p := range byProject {
		r.Projects = append(r.Projects, *p)
	}
	finishShares(r.Projects)
	for _, l := range happenedLines {
		if n := in.Events[l.kind]; n > 0 {
			r.Happened = append(r.Happened, countText(n, l))
		}
	}
	if n := in.Events[model.EventFindingResolved]; n > 0 {
		r.Fixed = append(r.Fixed, countText(n, eventLine{ar: func(n int) string { return "انتهت " + arProblems(n) }, enOne: "1 problem was resolved", enN: "%d problems were resolved"}))
	}
	if n := in.Events[model.EventIncidentClosed]; n > 0 {
		r.Fixed = append(r.Fixed, countText(n, eventLine{ar: func(n int) string { return "انتهى " + arSpikes(n) + " في المعالج" }, enOne: "1 CPU spike ended", enN: "%d CPU spikes ended"}))
	}
	for _, i := range in.Overview.Insights {
		if i.Severity != model.SeverityInfo && len(r.Next) < 5 {
			r.Next = append(r.Next, i.Title)
		}
	}
	top := []string{}
	for n, a := range r.Apps {
		if n == 3 || a.SharePct <= 0 {
			break
		}
		top = append(top, fmt.Sprintf("%s %.0f%%", a.Name, a.SharePct))
	}
	r.Summary = model.Text{
		AR: fmt.Sprintf("تقرير آخر %s للسيرفر %s: %s.", arCount(in.Days, "يوم", "يومين", "أيام", "يوماً"), in.Host, arCount(len(r.Apps), "تطبيق واحد", "تطبيقان", "تطبيقات", "تطبيقاً")),
		EN: fmt.Sprintf("Report for the last %d days on %s: %d apps.", in.Days, in.Host, len(r.Apps)),
	}
	if len(top) > 0 {
		r.Summary.AR += " أكثرها استهلاكاً: " + strings.Join(top, "، ") + "."
		r.Summary.EN += " Heaviest: " + strings.Join(top, ", ") + "."
	}
	if !r.HasHistory {
		r.Summary.AR += " لا يوجد سجل استهلاك محفوظ بعد، فالنسب من القرص والزيارات فقط."
		r.Summary.EN += " No usage history is stored yet, so shares come from disk and traffic only."
	}
	return r
}

func csvCell(s string) string {
	if s != "" && strings.ContainsAny(s[:1], "=+-@\t\r") {
		s = "'" + s
	}
	if strings.ContainsAny(s, "\",\n\r") {
		s = `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func ReportCSV(r model.Report) string {
	var b strings.Builder
	b.WriteString("kind,name,project,apps,avg_cpu_pct,cpu_share_pct,avg_mem_bytes,mem_share_pct,disk_bytes,disk_share_pct,requests,traffic_share_pct,share_pct\n")
	write := func(kind string, rows []model.ShareRow) {
		for _, x := range rows {
			fmt.Fprintf(&b, "%s,%s,%s,%d,%.2f,%.1f,%d,%.1f,%d,%.1f,%d,%.1f,%.1f\n", kind, csvCell(x.Name), csvCell(x.Project), x.Apps, x.AvgCPUPct, x.CPUSharePct, x.AvgMemBytes, x.MemSharePct, x.DiskBytes, x.DiskSharePct, x.Requests, x.TrafficSharePct, x.SharePct)
		}
	}
	write("app", r.Apps)
	write("project", r.Projects)
	return b.String()
}
