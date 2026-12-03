package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func slowOf(out []model.Insight) map[string]model.Insight {
	m := map[string]model.Insight{}
	for _, i := range out {
		if i.Kind == InsightSlowQueries {
			m[i.ID] = i
		}
	}
	return m
}

func TestInsights_SlowQueriesPerEngine(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	audit := model.FileAudit{At: now.Add(-time.Hour),
		SlowQueries: model.SlowQueries{Known: true, File: "/www/server/data/vps-slow.log", Count24h: 140, MaxSeconds: 12.5, LastAt: now.Add(-2 * time.Hour), Databases: []model.SlowDatabase{
			{Name: "shop", Count: 138, AvgSeconds: 3.2, MaxSeconds: 12.5, MaxRowsExamined: 5000000},
			{Name: "", Count: 2, AvgSeconds: 1, MaxSeconds: 1.2},
		}},
		PGSlowQueries: model.SlowQueries{Known: true, File: "/var/log/postgresql/postgresql-16-main.log", Count24h: 12, MaxSeconds: 2.4, Databases: []model.SlowDatabase{{Name: "crm_live", Count: 12, AvgSeconds: 1.4, MaxSeconds: 2.4}}},
	}
	got := slowOf(Insights(InsightsInput{Now: now, FileAudit: audit}))
	my, pg := got["slow_queries:mysql"], got["slow_queries:postgres"]
	if my.Severity != model.SeverityWarning || !strings.HasPrefix(my.Title.AR, "140 استعلاماً بطيئاً في MySQL") || len(my.Items) != 2 || my.Items[0].Subject != "shop" || my.Items[1].Subject != "-" {
		t.Errorf("mysql %+v", my)
	}
	if !strings.Contains(my.Why.AR, "5000000") || !strings.Contains(my.Why.AR, "12.5 ثانية") || !strings.Contains(my.Why.EN, "index") {
		t.Errorf("mysql why %+v", my.Why)
	}
	if len(my.Commands) != 1 || my.Commands[0] != "sudo mysqldumpslow -s c -t 10 '/www/server/data/vps-slow.log'" {
		t.Errorf("mysql commands %v", my.Commands)
	}
	if pg.Severity != model.SeverityInfo || !strings.HasPrefix(pg.Title.EN, "12 slow queries in PostgreSQL") || strings.Contains(pg.Why.AR, "فهرس") || len(pg.Commands) != 1 || !strings.Contains(pg.Commands[0], "postgresql-16-main.log") {
		t.Errorf("postgres %+v", pg)
	}
	if !my.Since.Equal(now.Add(-2 * time.Hour)) {
		t.Errorf("since %v", my.Since)
	}
}

func TestInsights_SlowQueriesStayQuietWhenFewStaleOrIgnored(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	busy := model.SlowQueries{Known: true, File: "/var/log/mysql/mysql-slow.log", Count24h: 500, MaxSeconds: 90, Databases: []model.SlowDatabase{{Name: "shop", Count: 500, AvgSeconds: 5, MaxSeconds: 90}}}
	few := busy
	few.Count24h = 9
	if got := slowOf(Insights(InsightsInput{Now: now, FileAudit: model.FileAudit{At: now, SlowQueries: few}})); len(got) != 0 {
		t.Errorf("a handful of slow queries raised %v", got)
	}
	if got := slowOf(Insights(InsightsInput{Now: now, FileAudit: model.FileAudit{At: now.Add(-48 * time.Hour), SlowQueries: busy}})); len(got) != 0 {
		t.Errorf("an old audit raised %v", got)
	}
	if got := slowOf(Insights(InsightsInput{Now: now, FileAudit: model.FileAudit{SlowQueries: busy}})); len(got) != 0 {
		t.Errorf("no audit yet raised %v", got)
	}
	if got := slowOf(Insights(InsightsInput{Now: now, FileAudit: model.FileAudit{At: now, SlowQueries: busy}, Ignored: map[string]bool{"slow_queries:mysql": true}})); len(got) != 0 {
		t.Errorf("an ignored insight came back: %v", got)
	}
	hostile := busy
	hostile.File = "/var/log/mysql/x; rm -rf ~.log"
	got := slowOf(Insights(InsightsInput{Now: now, FileAudit: model.FileAudit{At: now, SlowQueries: hostile}}))
	for _, c := range got["slow_queries:mysql"].Commands {
		if strings.Contains(c, "; rm") && !strings.Contains(c, "'") {
			t.Errorf("an unquoted hostile path reached a command: %q", c)
		}
	}
	if got["slow_queries:mysql"].Severity != model.SeverityWarning {
		t.Errorf("a 90 second query should warn: %+v", got["slow_queries:mysql"])
	}
}
