package analyze

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	InsightBrokenSites = "broken_sites"
	InsightStoppedApps = "stopped_apps"
	InsightStoppedUnit = "stopped_units"
	InsightFailedUnits = "failed_units"
	InsightUnusedApps  = "unused_apps"
	InsightDiskFilling = "disk_filling"
	InsightDiskWaste   = "disk_waste"
	InsightPressure    = "pressure"
	InsightNotifyFail  = "notify_failed"
	InsightDigest      = "digest"
	InsightRecurring   = "recurring_spikes"

	gib               = 1 << 30
	wasteWorthBytes   = 1 * gib
	diskSoonDays      = 30
	diskAttentionPct  = 85
	maxItemsPerRecord = 50
)

type InsightsInput struct {
	Now       time.Time
	Apps      []model.App
	Findings  []model.Finding
	FileAudit model.FileAudit
	Host      model.Host
	Status    []model.SignalStatus
	DiskTrend []model.HostPoint
	Channels  []model.ChannelStatus
	Ignored   map[string]bool
	Posture   model.Posture
	Incidents []model.Incident
	Watched   []model.Insight
}

var severityWeight = map[string]float64{model.SeverityCritical: 100, model.SeverityWarning: 50, model.SeverityInfo: 10}

func Insights(in InsightsInput) []model.Insight {
	var out []model.Insight
	add := func(i model.Insight, ok bool) {
		if !ok {
			return
		}
		if len(i.Items) > maxItemsPerRecord {
			i.Items = i.Items[:maxItemsPerRecord]
		}
		if i.ID == "" {
			i.ID = i.Kind
		}
		if in.Ignored[i.ID] {
			return
		}
		i.Impact = severityWeight[i.Severity]*i.Confidence + float64(i.SavesRAMBytes+i.SavesDiskBytes)/float64(gib)
		out = append(out, i)
	}
	add(brokenSites(in))
	add(stoppedApps(in))
	add(stoppedUnits(in))
	add(failedUnits(in))
	add(unusedApps(in))
	add(diskFilling(in))
	add(diskWaste(in))
	add(recurringSpikes(in))
	for _, s := range in.Status {
		add(pressure(s))
	}
	for _, c := range in.Channels {
		add(notifyFailed(c))
	}
	for _, i := range SecurityInsights(in.Now, in.Posture, in.Apps) {
		add(i, true)
	}
	for _, i := range slowQueries(in) {
		add(i, true)
	}
	for _, i := range in.Watched {
		add(i, true)
	}
	byGroup := AppOfGroup(in.Apps)
	for _, f := range in.Findings {
		add(fromFinding(in.Now, f, byGroup[f.GroupKey]))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Impact != out[j].Impact {
			return out[i].Impact > out[j].Impact
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func ports(ps []uint16) string {
	s := make([]string, len(ps))
	for i, p := range ps {
		s[i] = fmt.Sprintf("%d", p)
	}
	return strings.Join(s, ", ")
}

func earliest(a, b time.Time) time.Time {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

func brokenSites(in InsightsInput) (model.Insight, bool) {
	i := model.Insight{Kind: InsightBrokenSites, Severity: model.SeverityWarning, Confidence: 0.95, Commands: []string{"sudo nginx -t"}}
	visitors := 0
	for _, a := range in.Apps {
		for _, d := range a.Domains {
			if len(d.UpstreamMissing) == 0 {
				continue
			}
			target := model.Text{AR: "يوجّه إلى المنفذ " + ports(d.UpstreamMissing) + " ولا يوجد تطبيق يعمل عليه", EN: "proxies to port " + ports(d.UpstreamMissing) + " where nothing is listening"}
			if a.Kind != model.AppKindSite {
				target = model.Text{AR: "يوجّه إلى التطبيق " + a.Name + " وهو متوقف", EN: "proxies to the app " + a.Name + ", which is stopped"}
			}
			detail := join(target, lastText(in.Now, d.LastRequestAt), "، و", "; ")
			humans := d.Requests24h - d.BotRequests24h
			if humans > 0 {
				visitors += humans
				detail = join(detail, model.Text{AR: fmt.Sprintf("%d طلباً من زوار خلال آخر 24 ساعة حصلوا على خطأ", humans), EN: fmt.Sprintf("%d visitor requests in the last 24h got an error", humans)}, "، ", "; ")
			}
			i.Items = append(i.Items, model.InsightItem{Subject: d.Name, AppID: a.ID, Detail: detail, Since: a.StateSince})
			i.Technical = append(i.Technical, d.Name+" → "+d.File)
			siteCommand(&i, "curl -sSI https://%s", d.Name)
			i.Since = earliest(i.Since, a.StateSince)
		}
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{
		AR: arCount(n, "موقع واحد", "موقعان", "مواقع", "موقعاً") + " في nginx بلا تطبيق يعمل خلفه",
		EN: fmt.Sprintf("%d site(s) in nginx have no running app behind them", n),
	}
	i.Why = model.Text{
		AR: "إعدادات nginx ما زالت توجّه هذه المواقع إلى تطبيقات لا تعمل، فكل من يفتحها يحصل على خطأ 502.",
		EN: "nginx still routes these sites to apps that are not running, so every visitor gets a 502 error.",
	}
	i.Action = model.Text{
		AR: "لكل موقع: شغّل التطبيق إن كنت تحتاجه، أو احذف الموقع من لوحة التحكم إن انتهى استخدامه.",
		EN: "For each site: start the app if you still need it, or remove the site from your panel if it is retired.",
	}
	if visitors > 0 {
		i.Severity = model.SeverityCritical
	}
	return i, true
}

func stoppedApps(in InsightsInput) (model.Insight, bool) {
	i := model.Insight{Kind: InsightStoppedApps, Severity: model.SeverityInfo, Confidence: 0.9}
	for _, a := range in.Apps {
		if a.Kind != model.AppKindPM2 || a.State != model.AppStopped {
			continue
		}
		detail := join(model.Text{AR: "متوقف", EN: "stopped"}, sinceText(in.Now, a.StateSince, a.SinceExact), " ", " ")
		if a.StateReason == model.ReasonPM2NoDaemon {
			detail = model.Text{AR: "محفوظ في pm2 لكن pm2 نفسه لا يعمل لهذا المستخدم", EN: "saved in pm2 but the pm2 daemon of this user is not running"}
			if a.StateDetail.AR != "" {
				detail = a.StateDetail
			}
		}
		if len(a.Domains) > 0 {
			detail = join(detail, model.Text{AR: "وله موقع: " + a.Domains[0].Name, EN: "and it has a site: " + a.Domains[0].Name}, "، ", ", ")
			i.Severity = model.SeverityWarning
		}
		if a.Owner != "" {
			detail = join(detail, model.Text{AR: "المستخدم: " + a.Owner, EN: "user: " + a.Owner}, "، ", ", ")
		}
		i.Items = append(i.Items, model.InsightItem{Subject: a.Name, AppID: a.ID, Detail: detail, Since: a.StateSince})
		if arg, ok := shellArg(a.Name); ok && len(i.Commands) < 6 {
			i.Commands = append(i.Commands, "pm2 restart "+arg, "pm2 delete "+arg)
		}
		i.Since = earliest(i.Since, a.StateSince)
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{
		AR: arCount(n, "تطبيق واحد متوقف", "تطبيقان متوقفان", "تطبيقات متوقفة", "تطبيقاً متوقفاً") + " في pm2",
		EN: fmt.Sprintf("%d app(s) are stopped in pm2", n),
	}
	i.Why = model.Text{
		AR: "هذه التطبيقات مسجَّلة في pm2 لكنها لا تعمل الآن. قد تكون أوقفتها عمداً، أو توقفت بسبب خطأ.",
		EN: "These apps are registered in pm2 but are not running. You may have stopped them on purpose, or they failed.",
	}
	i.Action = model.Text{
		AR: "ادخل بحساب المستخدم صاحب التطبيق، ثم شغّل ما تحتاجه بالأمر الأول، واحذف ما انتهى استخدامه بالأمر الثاني حتى تبقى القائمة واضحة.",
		EN: "Log in as the user that owns the app, then restart the ones you need with the first command; delete retired ones with the second so the list stays clean.",
	}
	return i, true
}

func stoppedUnits(in InsightsInput) (model.Insight, bool) {
	i := model.Insight{Kind: InsightStoppedUnit, Severity: model.SeverityInfo, Confidence: 0.8}
	for _, a := range in.Apps {
		if a.Kind != model.AppKindSystemd || a.State != model.AppStopped || a.StateReason == model.ReasonUnitDisabled {
			continue
		}
		detail := a.StateDetail
		if len(a.Domains) > 0 {
			detail = join(detail, model.Text{AR: "ولها موقع: " + a.Domains[0].Name, EN: "and it has a site: " + a.Domains[0].Name}, "، ", ", ")
			i.Severity = model.SeverityWarning
		}
		i.Items = append(i.Items, model.InsightItem{Subject: a.Name, AppID: a.ID, Detail: detail, Since: a.StateSince})
		if arg, ok := shellArg(a.Name); ok && len(i.Commands) < 6 {
			i.Commands = append(i.Commands, "systemctl status "+arg+" --no-pager", "sudo systemctl start "+arg)
		}
		i.Since = earliest(i.Since, a.StateSince)
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{
		AR: arCount(n, "خدمة واحدة أضفتها لا تعمل", "خدمتان أضفتهما لا تعملان", "خدمات أضفتها لا تعمل", "خدمة أضفتها لا تعمل"),
		EN: fmt.Sprintf("%d service(s) you added are not running", n),
	}
	i.Why = model.Text{
		AR: "هذه خدمات عرّفتها أنت في النظام، وهي مفعّلة لكنها لا تعمل الآن ولم تفشل. قد يكون أحد أوقفها، أو لم تبدأ بعد إعادة تشغيل السيرفر.",
		EN: "These are services you defined yourself. They are enabled but not running, and they did not fail. Someone may have stopped them, or they did not start after the server restarted.",
	}
	i.Action = model.Text{
		AR: "انظر حالة كل خدمة بالأمر الأول، ثم شغّلها بالأمر الثاني إن كنت تحتاجها. وإن انتهى استخدامها فعطّلها حتى لا تظهر هنا.",
		EN: "Check each service with the first command, then start it with the second if you still need it. If it is retired, disable it so it no longer shows here.",
	}
	return i, true
}

func failedUnits(in InsightsInput) (model.Insight, bool) {
	i := model.Insight{Kind: InsightFailedUnits, Severity: model.SeverityWarning, Confidence: 0.9}
	for _, a := range in.Apps {
		if a.Kind != model.AppKindSystemd || a.State != model.AppFailed {
			continue
		}
		detail := join(model.Text{AR: "فشلت", EN: "failed"}, sinceText(in.Now, a.StateSince, a.SinceExact), " ", " ")
		if a.StateDetail.AR != "" {
			detail = join(detail, a.StateDetail, ": ", ": ")
		}
		i.Items = append(i.Items, model.InsightItem{Subject: a.Name, AppID: a.ID, Since: a.StateSince, Detail: detail})
		if arg, ok := shellArg(a.Name); ok && len(i.Commands) < 5 {
			i.Commands = append(i.Commands, "journalctl -u "+arg+" -n 50 --no-pager")
		}
		i.Since = earliest(i.Since, a.StateSince)
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{
		AR: arCount(n, "خدمة واحدة فشلت", "خدمتان فشلتا", "خدمات فشلت", "خدمة فشلت") + " في النظام",
		EN: fmt.Sprintf("%d system service(s) failed", n),
	}
	i.Why = model.Text{AR: "النظام حاول تشغيل هذه الخدمات وتوقفت بخطأ، ولن تعود للعمل من نفسها.", EN: "The system started these services and they exited with an error; they will not come back by themselves."}
	i.Action = model.Text{AR: "اقرأ آخر رسائل الخدمة بالأمر المرفق لتعرف التفاصيل، ثم أصلح السبب وأعد تشغيلها.", EN: "Read the service's last messages with the command for the details, fix the cause, then start it again."}
	return i, true
}

func unusedApps(in InsightsInput) (model.Insight, bool) {
	i := model.Insight{Kind: InsightUnusedApps, Severity: model.SeverityInfo, Confidence: 0.6}
	for _, a := range in.Apps {
		if !a.Unused {
			continue
		}
		detail := model.Text{
			AR: "يعمل ويحجز " + humanBytes(a.Mem.AnonBytes) + " من الذاكرة، ولم يُستخدم " + sinceText(in.Now, a.LastUsedAt, true).AR,
			EN: "running and holding " + humanBytes(a.Mem.AnonBytes) + " of memory, not used " + sinceText(in.Now, a.LastUsedAt, true).EN,
		}
		i.Items = append(i.Items, model.InsightItem{Subject: a.Name, AppID: a.ID, Detail: detail, Since: a.LastUsedAt, Bytes: a.Mem.AnonBytes})
		i.SavesRAMBytes += a.Mem.AnonBytes
		switch a.Kind {
		case model.AppKindPM2:
			addCommand(&i, "pm2 stop %s", a.Name)
		case model.AppKindSystemd:
			addCommand(&i, "sudo systemctl disable --now %s", a.Name)
		}
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{
		AR: arCount(n, "تطبيق واحد يعمل", "تطبيقان يعملان", "تطبيقات تعمل", "تطبيقاً يعمل") + " ويبدو أنه غير مستخدم",
		EN: fmt.Sprintf("%d running app(s) look unused", n),
	}
	i.Why = model.Text{
		AR: "لم يصل هذه التطبيقات أي طلب ولم تستهلك المعالج منذ مدة طويلة، لكنها ما زالت تحجز " + humanBytes(i.SavesRAMBytes) + " من الذاكرة.",
		EN: "These apps received no requests and used no CPU for a long time, yet they still hold " + humanBytes(i.SavesRAMBytes) + " of memory.",
	}
	i.Action = model.Text{
		AR: "تأكد أنها ليست مهام خلفية تعمل بصمت، ثم أوقف ما لا تحتاجه لتحرير الذاكرة.",
		EN: "Check they are not quiet background workers, then stop the ones you do not need to free the memory.",
	}
	return i, true
}

func DiskForecast(host model.Host, trend []model.HostPoint) model.Capacity {
	c := model.Capacity{}
	if total := float64(host.Mem.TotalBytes); total > 0 {
		c.MemUsedPct = float64(host.Mem.TotalBytes-min(host.Mem.AvailableBytes, host.Mem.TotalBytes)) / total * 100
		c.MemPeakPct = c.MemUsedPct
		for _, p := range trend {
			c.MemPeakPct = max(c.MemPeakPct, float64(p.MemUsedBytes)/total*100)
		}
	}
	d, ok := model.FullestDisk(host.Disks)
	if !ok {
		return c
	}
	c.Mount, c.UsedPct = d.Mount, d.UsedPct()
	if len(trend) < 12 {
		return c
	}
	span := trend[len(trend)-1].At.Sub(trend[0].At)
	if span < 12*time.Hour {
		return c
	}
	perDay := (trend[len(trend)-1].DiskUsedPct - trend[0].DiskUsedPct) / span.Hours() * 24
	c.GrowthPctPerDay, c.HasForecast = perDay, true
	if perDay > 0.01 {
		c.DaysUntilFull = (100 - c.UsedPct) / perDay
	}
	return c
}

func diskFilling(in InsightsInput) (model.Insight, bool) {
	c := DiskForecast(in.Host, in.DiskTrend)
	soon := c.HasForecast && c.DaysUntilFull > 0 && c.DaysUntilFull <= diskSoonDays
	if c.Mount == "" || (c.UsedPct < diskAttentionPct && !soon) {
		return model.Insight{}, false
	}
	i := model.Insight{Kind: InsightDiskFilling, ID: InsightDiskFilling + ":" + c.Mount, Severity: model.SeverityWarning, Confidence: 0.8, Since: in.Now}
	if c.UsedPct >= 95 || (soon && c.DaysUntilFull <= 7) {
		i.Severity = model.SeverityCritical
	}
	i.Title = model.Text{AR: fmt.Sprintf("%s ممتلئ بنسبة %.0f%%", diskName(c.Mount).AR, c.UsedPct), EN: fmt.Sprintf("%s is %.0f%% full", diskName(c.Mount).EN, c.UsedPct)}
	i.Why = model.Text{AR: "عند امتلاء القرص تتوقف قواعد البيانات والتطبيقات عن الكتابة وتبدأ بالتعطل.", EN: "When the disk fills up, databases and apps can no longer write and start failing."}
	if soon {
		days := int(c.DaysUntilFull)
		i.Why = model.Text{
			AR: fmt.Sprintf("بمعدل الزيادة الحالي (%.2f%% يومياً) سيمتلئ القرص خلال %s تقريباً.", c.GrowthPctPerDay, arCount(days, "يوم واحد", "يومين", "أيام", "يوماً")),
			EN: fmt.Sprintf("At the current growth (%.2f%% per day) the disk will be full in about %d day(s).", c.GrowthPctPerDay, days),
		}
	}
	i.Action = model.Text{AR: "افتح صفحة الملفات لترى أكبر المجلدات وما يمكن حذفه، وابدأ بملفات السجلات والنسخ الاحتياطية القديمة.", EN: "Open the Files page to see the biggest folders and what can be removed; start with logs and old backups."}
	if in.FileAudit.ReclaimableBytes > 0 {
		i.SavesDiskBytes = in.FileAudit.ReclaimableBytes
	}
	addCommand(&i, "sudo du -xh --max-depth=1 %s | sort -h | tail", c.Mount)
	if c.Mount == "/" || c.Mount == "/var" {
		i.Commands = append(i.Commands, "sudo journalctl --vacuum-size=500M")
	}
	return i, true
}

var wasteAR = map[string]string{"unrotated_log": "ملف سجل كبير بلا تدوير", "backup": "نسخة احتياطية أو أرشيف قديم", "node_modules": "مجلد node_modules", "deleted_open": "ملف محذوف ما زال مفتوحاً", "duplicate": "نسخة مكررة على الأرجح"}

func diskWaste(in InsightsInput) (model.Insight, bool) {
	if in.FileAudit.ReclaimableBytes < wasteWorthBytes {
		return model.Insight{}, false
	}
	i := model.Insight{Kind: InsightDiskWaste, Severity: model.SeverityInfo, Confidence: 0.7, Since: in.FileAudit.At, SavesDiskBytes: in.FileAudit.ReclaimableBytes}
	for n, w := range in.FileAudit.Waste {
		if n >= 8 {
			break
		}
		ar := wasteAR[w.Kind]
		if ar == "" {
			ar = w.Kind
		}
		i.Items = append(i.Items, model.InsightItem{Subject: w.Path, Bytes: w.Bytes, Since: in.FileAudit.At,
			Detail: model.Text{AR: ar + "، حجمه " + humanBytes(w.Bytes), EN: strings.ReplaceAll(w.Kind, "_", " ") + ", " + humanBytes(w.Bytes)}})
	}
	i.Title = model.Text{AR: "يمكن تحرير " + humanBytes(in.FileAudit.ReclaimableBytes) + " من القرص", EN: humanBytes(in.FileAudit.ReclaimableBytes) + " of disk space can be freed"}
	i.Why = model.Text{AR: "وُجدت ملفات سجلات كبيرة ونسخ احتياطية قديمة ومجلدات يمكن إعادة إنشائها.", EN: "Large logs, old backups and folders that can be recreated were found."}
	i.Action = model.Text{AR: "راجع القائمة واحذف ما لا تحتاجه. انقل النسخ الاحتياطية خارج السيرفر قبل حذفها.", EN: "Review the list and delete what you do not need. Move backups off the server before deleting them."}
	return i, true
}

var signalAR = map[string]string{model.SignalCPU: "استهلاك المعالج", model.SignalMemory: "استهلاك الذاكرة", model.SignalLoad: "الحمل على السيرفر", model.SignalSteal: "المعالج المسحوب من مزوّد الخدمة"}

func pressure(s model.SignalStatus) (model.Insight, bool) {
	name, known := signalAR[s.Signal]
	if !known || s.Level < model.LevelWarning {
		return model.Insight{}, false
	}
	i := model.Insight{Kind: InsightPressure, ID: InsightPressure + ":" + s.Signal, Severity: model.SeverityWarning, Confidence: 0.85, Technical: []string{s.Detail}}
	if s.Level == model.LevelCritical {
		i.Severity = model.SeverityCritical
	}
	value := fmt.Sprintf("%.0f%s", s.Value, s.Unit)
	if s.Unit == "" {
		value = fmt.Sprintf("%.2f", s.Value)
	}
	i.Title = model.Text{AR: name + " مرتفع الآن: " + value, EN: s.Signal + " is high right now: " + value}
	i.Why = model.Text{AR: "السيرفر يعمل قرب حدّه الأقصى، وقد تصبح المواقع أبطأ.", EN: "The server is running close to its limit and sites may get slower."}
	i.Action = model.Text{AR: "افتح صفحة التطبيقات لترى من يستهلك أكثر الآن.", EN: "Open the Apps page to see who is using the most right now."}
	switch s.Signal {
	case model.SignalMemory:
		i.Commands = []string{"ps aux --sort=-%mem | head"}
	case model.SignalCPU, model.SignalLoad:
		i.Commands = []string{"ps aux --sort=-%cpu | head"}
	}
	if s.Signal == model.SignalSteal {
		i.Why = model.Text{AR: "مزوّد الخدمة يأخذ جزءاً من وقت المعالج المخصص لك، وهذا خارج عن سيطرة تطبيقاتك.", EN: "Your provider is taking part of your CPU time; this is outside your apps' control."}
		i.Action = model.Text{AR: "إن استمر ذلك، تواصل مع مزوّد الخدمة أو انقل السيرفر إلى خطة أخرى.", EN: "If it continues, contact the provider or move to another plan."}
	}
	return i, true
}

type findingText struct{ title, why, action model.Text }

var findingTexts = map[string]findingText{
	RuleMemoryLeak: {
		model.Text{AR: "ذاكرة %s تزيد باستمرار", EN: "Memory of %s keeps growing"},
		model.Text{AR: "الذاكرة التي يحجزها التطبيق ترتفع بثبات ولا تعود للانخفاض، وهذه علامة على تسرّب في الذاكرة.", EN: "The memory the app holds rises steadily and never drops back, a sign of a memory leak."},
		model.Text{AR: "إعادة تشغيل التطبيق تحل المشكلة مؤقتاً. الحل الدائم هو إصلاح التسرّب في الكود.", EN: "Restarting the app fixes it for a while. The lasting fix is in the code."},
	},
	RuleCPUSpin: {
		model.Text{AR: "%s يستهلك المعالج بلا توقف", EN: "%s is using CPU nonstop"},
		model.Text{AR: "استهلاك المعالج مرتفع وثابت طوال الوقت، وليس مرتبطاً بفترات الذروة.", EN: "CPU use is high and flat all the time, not tied to busy hours."},
		model.Text{AR: "ابحث عن حلقة لا تنتهي أو مهمة تعيد المحاولة باستمرار داخل التطبيق.", EN: "Look for an endless loop or a job that keeps retrying inside the app."},
	},
	RuleFDLeak: {
		model.Text{AR: "%s يفتح ملفات واتصالات ولا يغلقها", EN: "%s opens files and connections without closing them"},
		model.Text{AR: "عدد الملفات والاتصالات المفتوحة يزيد باستمرار، وعند بلوغ الحد سيتوقف التطبيق عن قبول الطلبات.", EN: "Open files and connections keep increasing; at the limit the app will stop accepting requests."},
		model.Text{AR: "راجع إغلاق اتصالات قاعدة البيانات والملفات في الكود.", EN: "Review how database connections and files are closed in the code."},
	},
	RuleCrashLoop: {
		model.Text{AR: "%s يتعطل ويعيد التشغيل بشكل متكرر", EN: "%s keeps crashing and restarting"},
		model.Text{AR: "التطبيق يتوقف ثم يُعاد تشغيله مرات كثيرة، فهو غير مستقر.", EN: "The app stops and is restarted many times; it is unstable."},
		model.Text{AR: "اقرأ سجل الأخطاء لمعرفة سبب التعطل.", EN: "Read the error log to find why it crashes."},
	},
	RuleStarved: {
		model.Text{AR: "%s لا يجد ذاكرة كافية", EN: "%s is short of memory"},
		model.Text{AR: "النظام نقل جزءاً من ذاكرة التطبيق إلى القرص، وهذا يجعله بطيئاً.", EN: "The system moved part of the app's memory to disk, which makes it slow."},
		model.Text{AR: "حرّر ذاكرة بإيقاف ما لا تحتاجه، أو زد ذاكرة السيرفر.", EN: "Free memory by stopping what you do not need, or add memory to the server."},
	},
}

func subjectOf(groupKey string) string {
	for _, p := range []string{"pm2:", "exe:", "comm:", "vhost:"} {
		if s, ok := strings.CutPrefix(groupKey, p); ok {
			return s
		}
	}
	return strings.TrimSuffix(groupKey, ".service")
}

func AppOfGroup(apps []model.App) map[string]string {
	out := map[string]string{}
	for _, a := range apps {
		for _, k := range a.GroupKeys {
			out[k] = a.ID
		}
	}
	return out
}

func fromFinding(now time.Time, f model.Finding, appID string) (model.Insight, bool) {
	t, ok := findingTexts[f.Rule]
	if !ok || t.title.AR == "" {
		return model.Insight{}, false
	}
	name := subjectOf(f.GroupKey)
	since := f.FirstSeen
	if since.IsZero() {
		since = now
	}
	i := model.Insight{
		Kind: f.Rule, ID: f.Rule + ":" + f.GroupKey, Severity: model.SeverityWarning, Confidence: 0.75, Since: since,
		Title:     model.Text{AR: fmt.Sprintf(t.title.AR, name), EN: fmt.Sprintf(t.title.EN, name)},
		Why:       t.why,
		Action:    t.action,
		Technical: []string{f.Evidence.EN, f.Advice.EN},
		Items:     []model.InsightItem{{Subject: name, AppID: appID, Since: since}},
	}
	if f.Rule == RuleStarved {
		i.Commands = []string{"ps aux --sort=-%mem | head"}
	} else if format, arg := logsCommand(f.GroupKey); format != "" {
		addCommand(&i, format, arg)
	}
	return i, true
}

func MarkWarming(o *model.Overview) {
	o.Warming = true
	if o.Level == model.LevelNormal {
		o.Summary = model.Text{AR: "السيرفر يعمل، والفحص الأول لم يكتمل بعد، وتظهر النتائج خلال دقيقتين.", EN: "The server is running. The first checks are still in progress; results appear within two minutes."}
	}
}

func BuildOverview(now time.Time, apps []model.App, insights []model.Insight, capacity model.Capacity) model.Overview {
	o := model.Overview{At: now, Level: model.LevelNormal, Insights: insights, Capacity: capacity}
	if insights == nil {
		o.Insights = []model.Insight{}
	}
	for _, a := range apps {
		if a.System {
			continue
		}
		switch {
		case a.Unused:
			o.AppCounts.Unused++
			o.AppCounts.Running++
		case a.State == model.AppRunning:
			o.AppCounts.Running++
		case a.State == model.AppBroken:
			o.AppCounts.Broken++
		case a.State == model.AppStopped || a.State == model.AppFailed:
			o.AppCounts.Stopped++
		}
	}
	attention := 0
	var worst *model.Insight
	for n := range insights {
		i := &insights[n]
		if i.SavesRAMBytes > 0 || i.SavesDiskBytes > 0 {
			o.Cleanup.RAMBytes += i.SavesRAMBytes
			o.Cleanup.DiskBytes = max(o.Cleanup.DiskBytes, i.SavesDiskBytes)
			o.Cleanup.Count++
		}
		if i.Severity == model.SeverityInfo {
			continue
		}
		attention++
		if i.Severity == model.SeverityCritical && (worst == nil || worst.Severity != model.SeverityCritical) {
			worst = i
			o.Level = model.LevelCritical
		} else if o.Level < model.LevelWarning {
			o.Level = model.LevelWarning
		}
	}
	switch {
	case worst != nil && attention > 1:
		o.Summary = model.Text{
			AR: "هناك " + arCount(attention, "أمر واحد يحتاج", "أمران يحتاجان", "أمور تحتاج", "أمراً يحتاج") + " انتباهك، وأهمها: " + worst.Title.AR + ".",
			EN: fmt.Sprintf("%d things need your attention. The most urgent: %s.", attention, worst.Title.EN),
		}
	case worst != nil:
		o.Summary = model.Text{AR: "هناك مشكلة تحتاج انتباهك الآن: " + worst.Title.AR + ".", EN: "One problem needs you now: " + worst.Title.EN + "."}
	case attention > 0:
		o.Summary = model.Text{
			AR: "السيرفر يعمل، وهناك " + arCount(attention, "أمر واحد يحتاج", "أمران يحتاجان", "أمور تحتاج", "أمراً يحتاج") + " انتباهك.",
			EN: fmt.Sprintf("The server is running, and %d thing(s) need your attention.", attention),
		}
	default:
		o.Summary = model.Text{AR: "السيرفر يعمل بشكل جيد، ولا يوجد ما يحتاج انتباهك الآن.", EN: "The server is running well and nothing needs your attention right now."}
	}
	return o
}

func notifyFailed(c model.ChannelStatus) (model.Insight, bool) {
	if !c.Failing() {
		return model.Insight{}, false
	}
	name := c.Name
	if name == "" {
		name = c.ID
	}
	return model.Insight{
		Kind: InsightNotifyFail, ID: InsightNotifyFail + ":" + c.ID, Severity: model.SeverityWarning, Confidence: 0.9, Since: c.LastErrorAt,
		Title:     model.Text{AR: "تعذّر إرسال الإشعارات إلى القناة " + name, EN: "Notifications to the channel " + name + " are failing"},
		Why:       model.Text{AR: "آخر محاولة إرسال فشلت، فلن تصلك التنبيهات على هذه القناة.", EN: "The last delivery attempt failed, so alerts will not reach you on this channel."},
		Action:    model.Text{AR: "افتح الإعدادات، وتأكد من عنوان القناة، ثم أرسل رسالة تجريبية.", EN: "Open Settings, check the channel address, then send a test message."},
		Technical: []string{c.Type + ": " + c.LastError},
	}, true
}

func Digest(o model.Overview) model.Insight {
	d := model.Insight{Kind: InsightDigest, ID: InsightDigest, Severity: model.SeverityInfo, Title: o.Summary}
	c := o.Capacity
	var whyAR, whyEN []string
	if c.Mount != "" {
		name := diskName(c.Mount)
		whyAR = append(whyAR, fmt.Sprintf("%s ممتلئ بنسبة %.0f%%", name.AR, c.UsedPct))
		whyEN = append(whyEN, fmt.Sprintf("%s is %.0f%% full", name.EN, c.UsedPct))
		if c.HasForecast && c.GrowthPctPerDay > 0 {
			whyAR = append(whyAR, fmt.Sprintf("زاد امتلاؤه %.1f%% هذا الأسبوع", c.GrowthPctPerDay*7))
			whyEN = append(whyEN, fmt.Sprintf("it grew %.1f%% this week", c.GrowthPctPerDay*7))
			if c.DaysUntilFull > 0 {
				whyAR = append(whyAR, "وسيمتلئ خلال "+arDuration(time.Duration(c.DaysUntilFull*24)*time.Hour))
				whyEN = append(whyEN, fmt.Sprintf("and will be full in about %.0f days", c.DaysUntilFull))
			}
		}
	}
	whyAR = append(whyAR, fmt.Sprintf("الذاكرة مستخدمة بنسبة %.0f%%", c.MemUsedPct))
	whyEN = append(whyEN, fmt.Sprintf("memory is %.0f%% used", c.MemUsedPct))
	d.Why = model.Text{AR: strings.Join(whyAR, "، ") + ".", EN: strings.Join(whyEN, ", ") + "."}
	n := 0
	for _, i := range o.Insights {
		if i.Severity == model.SeverityInfo || n == 3 {
			continue
		}
		n++
		d.Items = append(d.Items, model.InsightItem{Subject: fmt.Sprint(n), Detail: i.Title})
	}
	if o.Cleanup.RAMBytes > 0 || o.Cleanup.DiskBytes > 0 {
		d.Action = model.Text{
			AR: "يمكن تحرير " + humanBytes(o.Cleanup.RAMBytes) + " من الذاكرة و" + humanBytes(o.Cleanup.DiskBytes) + " من القرص. التفاصيل في لوحة vpswatch.",
			EN: "You can free " + humanBytes(o.Cleanup.RAMBytes) + " of memory and " + humanBytes(o.Cleanup.DiskBytes) + " of disk. Details are in the vpswatch dashboard.",
		}
	}
	return d
}
