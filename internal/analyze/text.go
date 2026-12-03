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
