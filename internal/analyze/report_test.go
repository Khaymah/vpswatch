package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestReport_SharesProjectsAndCSV(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	apps := []model.App{
		{ID: "pm2:shop", Name: "shop", GroupKeys: []string{"pm2:shop"}, Dir: "/www/wwwroot/shop", Domains: []model.AppDomain{{Name: "shop.example.com", File: "/v/shop.conf"}}},
		{ID: "pm2:blog", Name: "=cmd()", GroupKeys: []string{"pm2:blog"}, Dir: "/www/wwwroot/blog", Domains: []model.AppDomain{{Name: "blog.example.com", File: "/v/blog.conf"}}},
		{ID: "pm2:idle", Name: "idle, \"quoted\"", GroupKeys: []string{"pm2:idle"}},
		{ID: "unit:nginx.service", Name: "nginx", System: true, GroupKeys: []string{"nginx.service"}},
	}
	r := Report(ReportInput{Now: now, Days: 30, Host: "vps1", Apps: apps,
		Averages: map[string]AppAverage{"pm2:shop": {AvgCPUPct: 30, AvgAnonBytes: float64(3 * gib), Samples: 700}, "pm2:blog": {AvgCPUPct: 10, AvgAnonBytes: float64(gib), Samples: 700}, "nginx.service": {AvgCPUPct: 50, Samples: 700}},
		Traffic:  map[string]int{"/v/shop.conf": 9000, "/v/blog.conf": 1000},
		Audit:    model.FileAudit{Paths: []model.PathUsage{{Path: "/www/wwwroot/shop", Bytes: 6 * gib}, {Path: "/www/wwwroot/blog", Bytes: 2 * gib}}},
		Projects: map[string]string{"pm2:shop": "عميل أ", "pm2:blog": "عميل أ"},
		Events:   map[string]int{model.EventIncidentOpened: 4, model.EventAppDeployed: 1, model.EventFindingResolved: 2},
		Overview: model.Overview{Insights: []model.Insight{{Severity: model.SeverityWarning, Title: model.Text{AR: "القرص ممتلئ", EN: "disk full"}}, {Severity: model.SeverityInfo, Title: model.Text{AR: "للعلم"}}}},
	})
	if len(r.Apps) != 3 || r.Apps[0].Name != "shop" || r.Apps[0].CPUSharePct != 75 || r.Apps[0].MemSharePct != 75 || r.Apps[0].DiskSharePct != 75 || r.Apps[0].TrafficSharePct != 90 || r.Apps[0].SharePct != 75 {
		t.Fatalf("apps %+v", r.Apps)
	}
	if len(r.Projects) != 2 || r.Projects[0].Name != "عميل أ" || r.Projects[0].Apps != 2 || r.Projects[0].SharePct != 100 || r.Projects[1].Name != "" {
		t.Fatalf("projects %+v", r.Projects)
	}
	if !r.HasHistory || len(r.Happened) != 2 || r.Happened[0].AR != "4 ارتفاعات في استهلاك المعالج" || r.Happened[1].AR != "نُشرت نسخ جديدة مرة واحدة" || r.Happened[1].EN != "1 deploy" || len(r.Fixed) != 1 || r.Fixed[0].AR != "انتهت مشكلتان" || len(r.Next) != 1 {
		t.Errorf("story: happened %+v fixed %+v next %+v", r.Happened, r.Fixed, r.Next)
	}
	if !strings.Contains(r.Summary.AR, "shop 75%") || !strings.Contains(r.Summary.AR, "آخر 30 يوماً") || !strings.Contains(r.Summary.AR, "3 تطبيقات") || !strings.Contains(r.Summary.EN, "vps1") {
		t.Errorf("summary %+v", r.Summary)
	}
	csv := ReportCSV(r)
	lines := strings.Split(strings.TrimSpace(csv), "\n")
	if len(lines) != 6 || !strings.HasPrefix(lines[1], "app,shop,عميل أ,1,30.00,75.0,") {
		t.Fatalf("csv:\n%s", csv)
	}
	if !strings.Contains(csv, "app,'=cmd(),") || !strings.Contains(csv, `"idle, ""quoted"""`) {
		t.Errorf("csv cells not neutralised:\n%s", csv)
	}
	empty := Report(ReportInput{Now: now, Host: "h"})
	if empty.Days != 30 || empty.HasHistory || empty.Apps == nil || !strings.Contains(empty.Summary.EN, "No usage history") {
		t.Errorf("empty report %+v", empty)
	}
}
