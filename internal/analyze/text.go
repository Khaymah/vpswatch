package analyze

import (
	"fmt"
	"regexp"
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

func diskName(mount string) model.Text {
	if mount == "/" {
		return model.Text{AR: "القرص الرئيسي (/)", EN: "The main disk (/)"}
	}
	return model.Text{AR: "القرص (" + mount + ")", EN: "Disk " + mount}
}
