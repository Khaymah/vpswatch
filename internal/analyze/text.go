package analyze

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func arCount(n int, one, two, few, many string) string {
	switch {
	case n == 1:
		return one
	case n == 2:
		return two
	case n >= 3 && n <= 10:
		return fmt.Sprintf("%d %s", n, few)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func arDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "لحظات"
	case d < time.Hour:
		return arCount(int(d/time.Minute), "دقيقة", "دقيقتين", "دقائق", "دقيقة")
	case d < 48*time.Hour:
		return arCount(int(d/time.Hour), "ساعة", "ساعتين", "ساعات", "ساعة")
	}
	return arCount(int(d/(24*time.Hour)), "يوم", "يومين", "أيام", "يوماً")
}

func enDuration(d time.Duration) string {
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", n, unit)
	}
	switch {
	case d < time.Minute:
		return "moments"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute")
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour")
	}
	return plural(int(d/(24*time.Hour)), "day")
}

func sinceText(now, t time.Time, exact bool) model.Text {
	if t.IsZero() {
		return model.Text{AR: "منذ وقت غير معروف", EN: "for an unknown time"}
	}
	d := now.Sub(t)
	if exact {
		return model.Text{AR: "منذ " + arDuration(d), EN: "for " + enDuration(d)}
	}
	return model.Text{AR: "منذ " + arDuration(d) + " على الأقل", EN: "for at least " + enDuration(d)}
}

func lastText(now, t time.Time) model.Text {
	if t.IsZero() {
		return model.Text{AR: "لم يصله أي طلب مسجَّل", EN: "no recorded request"}
	}
	d := now.Sub(t)
	return model.Text{AR: "آخر طلب منذ " + arDuration(d), EN: "last request " + enDuration(d) + " ago"}
}

func join(a, b model.Text, sepAR, sepEN string) model.Text {
	return model.Text{AR: a.AR + sepAR + b.AR, EN: a.EN + sepEN + b.EN}
}

var plainArg = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@:/+-]*$`)

func shellArg(s string) (string, bool) {
	switch {
	case s == "" || strings.HasPrefix(s, "-"):
		return "", false
	case plainArg.MatchString(s):
		return s, true
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'", true
}

const maxCommands = 6

func addCommand(i *model.Insight, format, name string) {
	arg, ok := shellArg(name)
	if !ok || len(i.Commands) >= maxCommands {
		return
	}
	if c := fmt.Sprintf(format, arg); !slices.Contains(i.Commands, c) {
		i.Commands = append(i.Commands, c)
	}
}

func siteCommand(i *model.Insight, format, domain string) {
	if !strings.HasPrefix(domain, "*") && !strings.HasPrefix(domain, "_") {
		addCommand(i, format, domain)
	}
}

func logsCommand(groupKey string) (string, string) {
	if name, ok := strings.CutPrefix(groupKey, "pm2:"); ok {
		return "pm2 logs %s --lines 50 --nostream", name
	}
	if strings.HasSuffix(groupKey, ".service") && !strings.Contains(groupKey, ":") {
		return "journalctl -u %s -n 50 --no-pager", groupKey
	}
	return "", ""
}

func unitFailure(u model.Unit) model.Text {
	switch u.Result {
	case "exit-code":
		if u.ExitStatus != 0 {
			return model.Text{AR: fmt.Sprintf("خرجت برمز الخطأ %d", u.ExitStatus), EN: fmt.Sprintf("it exited with error code %d", u.ExitStatus)}
		}
		return model.Text{AR: "خرجت بخطأ", EN: "it exited with an error"}
	case "oom-kill":
		return model.Text{AR: "أوقفها النظام لأن الذاكرة امتلأت", EN: "the system killed it because memory ran out"}
	case "signal":
		return model.Text{AR: "أُوقفت بإشارة من النظام أو من مستخدم", EN: "it was killed by a signal"}
	case "core-dump":
		return model.Text{AR: "تعطّل البرنامج نفسه وأُغلق", EN: "the program crashed"}
	case "timeout":
		return model.Text{AR: "لم تبدأ أو لم تتوقف في الوقت المسموح", EN: "it did not start or stop within the allowed time"}
	case "start-limit-hit":
		return model.Text{AR: "فشلت مرات متتالية فتوقف النظام عن إعادة تشغيلها", EN: "it failed repeatedly, so the system stopped restarting it"}
	case "watchdog":
		return model.Text{AR: "توقفت عن الاستجابة فأوقفها النظام", EN: "it stopped responding and the system killed it"}
	case "resources":
		return model.Text{AR: "لم يجد النظام الموارد اللازمة لتشغيلها", EN: "the system could not get the resources to start it"}
	}
	return model.Text{}
}

func unitStop(u model.Unit) (string, model.Text) {
	switch {
	case u.UnitFileState == "disabled" || u.UnitFileState == "masked":
		return model.ReasonUnitDisabled, model.Text{AR: "معطّلة عمداً، فلا تبدأ مع السيرفر", EN: "disabled on purpose, so it does not start with the server"}
	case u.StartedAt.IsZero():
		return model.ReasonUnitNotStart, model.Text{AR: "مفعّلة لكنها لم تعمل منذ آخر تشغيل للسيرفر", EN: "enabled, but it has not run since the server last started"}
	}
	return model.ReasonUnitStopped, model.Text{AR: "أُوقفت بعد أن كانت تعمل، ولم تفشل", EN: "it was stopped after running, without a failure"}
}

func diskName(mount string) model.Text {
	if mount == "/" {
		return model.Text{AR: "القرص الرئيسي (/)", EN: "The main disk (/)"}
	}
	return model.Text{AR: "القرص (" + mount + ")", EN: "Disk " + mount}
}

var causeAR = map[string]string{"unknown": "المعالج", "cpu": "المعالج", "iowait": "انتظار القرص", "steal": "ما يأخذه المزوّد من المعالج", "mixed": "المعالج وانتظار القرص"}

func IncidentText(inc model.Incident, closed bool) model.Text {
	cause := causeAR[inc.Cause.String()]
	if cause == "" {
		cause = inc.Cause.String()
	}
	if closed {
		d := inc.EndedAt.Sub(inc.StartedAt).Round(time.Second)
		return model.Text{
			AR: fmt.Sprintf("انتهى ارتفاع %s بعد %s، وبلغت الذروة %.0f%%", cause, arDuration(d), inc.PeakCPUPct),
			EN: fmt.Sprintf("The %s spike ended after %s; the peak was %.0f%%", inc.Cause, d, inc.PeakCPUPct),
		}
	}
	return model.Text{
		AR: fmt.Sprintf("بدأ ارتفاع في %s، وبلغ %.0f%%", cause, inc.PeakCPUPct),
		EN: fmt.Sprintf("A %s spike started and reached %.0f%%", inc.Cause, inc.PeakCPUPct),
	}
}

func FindingText(f model.Finding, resolved bool) model.Text {
	name := subjectOf(f.GroupKey)
	title := model.Text{AR: "مشكلة في " + name + " (" + f.Rule + ")", EN: "A problem in " + name + " (" + f.Rule + ")"}
	if t, ok := findingTexts[f.Rule]; ok && t.title.AR != "" {
		title = model.Text{AR: fmt.Sprintf(t.title.AR, name), EN: fmt.Sprintf(t.title.EN, name)}
	}
	if resolved {
		return model.Text{AR: "انتهت المشكلة: " + title.AR, EN: "Resolved: " + title.EN}
	}
	return title
}

func FileChangeText(path string, count int) model.Text {
	if count > 1 {
		return model.Text{AR: fmt.Sprintf("تغيّر %d مسار داخل %s", count, path), EN: fmt.Sprintf("%d paths changed under %s", count, path)}
	}
	return model.Text{AR: "تغيّر الملف " + path, EN: "The file " + path + " changed"}
}
