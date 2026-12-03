package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/profile"
)

func TestOverview_CollectsRanksAndEscapes(t *testing.T) {
	good := serverSummary{Version: "v0.5.0", Hostname: "mail",
		Overview: model.Overview{Level: model.LevelCritical, Summary: model.Text{AR: "هناك مشكلتان", EN: "two problems"},
			Capacity: model.Capacity{UsedPct: 78, MemUsedPct: 88, HasForecast: true, DaysUntilFull: 18},
			Insights: []model.Insight{{Severity: model.SeverityCritical, Title: model.Text{AR: "<script>alert(1)</script> موقع لا يعمل", EN: "site down\x1b[31m"}}, {Severity: model.SeverityInfo, Title: model.Text{AR: "للعلم", EN: "fyi"}}}},
		Projects: []model.ShareRow{{Name: "عميل أ", SharePct: 60}, {Name: "", SharePct: 40}}}
	raw, _ := json.Marshal(good)
	ssh := func(_ context.Context, _ bool, _ io.Reader, args ...string) (string, error) {
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "BatchMode=yes") || !strings.Contains(joined, " -- ") || !strings.HasSuffix(joined, "vpswatch summary") {
			t.Errorf("ssh args: %s", joined)
		}
		switch {
		case strings.Contains(joined, "sab@mail"):
			return string(raw), nil
		case strings.Contains(joined, "root@junk"):
			return "<html>login banner</html>", nil
		}
		return "", errors.New("timeout")
	}
	servers := []profile.Server{{Name: "down", Host: "down.example.com", User: "root"}, {Name: "junk", Host: "junk", User: "root"}, {Name: "mail", Host: "mail", User: "sab", MonthlyCost: 20, Currency: "USD"}}
	rows := collectSummaries(context.Background(), ssh, servers)
	if len(rows) != 3 || rows[0].Server.Name != "mail" || rows[0].Level() != "critical" || len(rows[0].Problems) != 1 || rows[1].Err == "" || rows[2].Err == "" {
		t.Fatalf("rows %+v", rows)
	}
	var out bytes.Buffer
	printOverview(&out, rows)
	text := out.String()
	if !strings.Contains(text, "mail") || !strings.Contains(text, "18 days") || !strings.Contains(text, "[critical] site down[31m") || strings.Contains(text, "\x1b") || !strings.Contains(text, "12.00 USD") || !strings.Contains(text, "(no project)") {
		t.Errorf("terminal output:\n%s", text)
	}
	page, err := renderOverview(rows, time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	if strings.Contains(html, "<script>alert") || !strings.Contains(html, "&lt;script&gt;") || !strings.Contains(html, `dir="rtl"`) || !strings.Contains(html, "12.00 USD") || !strings.Contains(html, "لم نحصل على ملخص") {
		t.Errorf("page:\n%s", html)
	}
}
