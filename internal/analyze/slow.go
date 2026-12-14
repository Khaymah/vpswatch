package analyze

import (
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	InsightSlowQueries = "slow_queries"

	slowInfoPerDay     = 10
	slowWarnPerDay     = 100
	slowWarnSeconds    = 60
	slowManyRows       = 100000
	slowAuditMaxAge    = 26 * time.Hour
	slowItemsPerEngine = 5
)

func secondsText(sec float64) model.Text {
	if sec >= 60 {
		d := time.Duration(sec * float64(time.Second))
		return model.Text{AR: arDuration(d), EN: enDuration(d)}
	}
	return model.Text{AR: fmt.Sprintf("%.1f ثانية", sec), EN: fmt.Sprintf("%.1f s", sec)}
}

func slowInsight(engine, label string, q model.SlowQueries) (model.Insight, bool) {
	i := model.Insight{ID: InsightSlowQueries + ":" + engine, Kind: InsightSlowQueries, Severity: model.SeverityInfo, Confidence: 0.7, Since: q.LastAt}
	if !q.Known || q.Count24h < slowInfoPerDay {
		return i, false
	}
	if q.Count24h >= slowWarnPerDay || q.MaxSeconds >= slowWarnSeconds {
		i.Severity = model.SeverityWarning
	}
	longest := secondsText(q.MaxSeconds)
	i.Title = model.Text{
		AR: arCount(q.Count24h, "استعلام بطيء واحد", "استعلامان بطيئان", "استعلامات بطيئة", "استعلاماً بطيئاً") + " في " + label + " خلال 24 ساعة",
		EN: fmt.Sprintf("%d slow queries in %s in 24 hours", q.Count24h, label),
	}
	i.Why = model.Text{
		AR: "أطول استعلام استغرق " + longest.AR + ". الاستعلام البطيء يحجز اتصالاً بقاعدة البيانات، فتتأخر الصفحات التي تنتظره.",
		EN: "The longest query took " + longest.EN + ". A slow query holds a database connection, so the pages waiting for it are delayed.",
	}
	var rows uint64
	for n, d := range q.Databases {
		rows = max(rows, d.MaxRowsExamined)
		if n >= slowItemsPerEngine {
			continue
		}
		avg, top := secondsText(d.AvgSeconds), secondsText(d.MaxSeconds)
		subject := d.Name
		if subject == "" {
			subject = "-"
		}
		i.Items = append(i.Items, model.InsightItem{Subject: subject, Detail: model.Text{
			AR: arCount(d.Count, "استعلام واحد", "استعلامان", "استعلامات", "استعلاماً") + "، المتوسط " + avg.AR + "، الأطول " + top.AR,
			EN: fmt.Sprintf("%d queries, average %s, longest %s", d.Count, avg.EN, top.EN),
		}})
	}
	if rows >= slowManyRows {
		i.Why.AR += fmt.Sprintf(" أحد الاستعلامات فحص %d صفاً، وهذا يدل غالباً على جدول بلا فهرس (index) مناسب.", rows)
		i.Why.EN += fmt.Sprintf(" One query examined %d rows, which usually means a table without a fitting index.", rows)
	}
	i.Action = model.Text{
		AR: "اعرف أكثر الاستعلامات تكراراً بالأمر التالي، ثم أضف الفهرس المناسب أو عدّل الاستعلام في التطبيق.",
		EN: "Find the most repeated queries with the command below, then add the right index or change the query in the app.",
	}
	if file, ok := shellArg(q.File); ok {
		if engine == "mysql" {
			i.Commands = []string{"sudo mysqldumpslow -s c -t 10 " + file}
		} else {
			i.Commands = []string{"sudo grep 'duration:' " + file + " | tail -n 50"}
		}
	}
	return i, true
}

func slowQueries(in InsightsInput) []model.Insight {
	var out []model.Insight
	if in.FileAudit.At.IsZero() || in.Now.Sub(in.FileAudit.At) > slowAuditMaxAge {
		return out
	}
	if i, ok := slowInsight("mysql", "MySQL", in.FileAudit.SlowQueries); ok {
		out = append(out, i)
	}
	if i, ok := slowInsight("postgres", "PostgreSQL", in.FileAudit.PGSlowQueries); ok {
		out = append(out, i)
	}
	return out
}
