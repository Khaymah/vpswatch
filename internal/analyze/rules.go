package analyze

import (
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	RuleMemoryLeak      = "memory_leak"
	RuleCPUSpin         = "cpu_spin"
	RuleIdleHog         = "idle_hog"
	RuleOverProvisioned = "over_provisioned"
	RuleFDLeak          = "fd_leak"
	RuleStarved         = "starved"
	RuleCrashLoop       = "crash_loop"
	RuleUnitFailed      = "unit_failed"
)

const mib = 1 << 20

type RuleInput struct {
	Group              model.Group
	Stats              GroupStats
	Unit               *model.Unit
	RestartsInWindow   int
	CPUCount           int
	HostMemTotalBytes  uint64
	HostMemPressurePct float64
	Now                time.Time
}

func Evaluate(in RuleInput) []model.Finding {
	var out []model.Finding
	add := func(rule string, v model.Verdict, evidence, advice model.Text) {
		out = append(out, model.Finding{GroupKey: in.Group.Key, Rule: rule, Verdict: v, Evidence: evidence, Advice: advice, FirstSeen: in.Now, LastSeen: in.Now})
	}
	st := in.Stats
	cores := max(in.CPUCount, 1)
	corePct := 100 / float64(cores)

	if st.Span >= 6*time.Hour && st.AnonSlope.R2 >= 0.8 {
		growth := st.AnonSlope.PerHour
		if growth >= 5*mib && growth >= 0.02*float64(st.AnonStartBytes+1) {
			add(RuleMemoryLeak, model.VerdictLeaking,
				model.Text{
					AR: fmt.Sprintf("زادت الذاكرة المحجوزة من %s إلى %s خلال %s (+%s في الساعة، R²=%.2f)", bytes(st.AnonStartBytes), bytes(st.AnonEndBytes), arDuration(st.Span), bytes(uint64(growth)), st.AnonSlope.R2),
					EN: fmt.Sprintf("anon memory grew from %s to %s over %s (+%s/h, R²=%.2f)", bytes(st.AnonStartBytes), bytes(st.AnonEndBytes), hours(st.Span), bytes(uint64(growth)), st.AnonSlope.R2),
				},
				model.Text{
					AR: "ابحث عن ذاكرة مؤقتة أو طوابير أو مستمعين لا يُحرَّرون أبداً، وقارن لقطتين للذاكرة بينهما ساعة. إعادة التشغيل تؤجل المشكلة فقط.",
					EN: "Look for unbounded caches, queues or listeners that are never released; compare heap snapshots an hour apart. A restart only resets the clock.",
				})
		}
	}

	if st.Span >= time.Hour && st.AvgCPUPct >= 0.9*corePct && st.P95CPUPct-st.AvgCPUPct <= 0.1*corePct && st.AvgIOBytesSec < 64*1024 {
		add(RuleCPUSpin, model.VerdictWasteful,
			model.Text{
				AR: fmt.Sprintf("يستهلك %.1f%% من معالج السيرفر بثبات (≈%.1f نواة) خلال %s، ولا يكاد يقرأ أو يكتب شيئاً", st.AvgCPUPct, st.AvgCPUPct/corePct, arDuration(st.Span)),
				EN: fmt.Sprintf("steady %.1f%% of host CPU (≈%.1f cores) for %s with almost no I/O", st.AvgCPUPct, st.AvgCPUPct/corePct, hours(st.Span)),
			},
			model.Text{
				AR: "خط معالج ثابت بلا قراءة أو كتابة يعني غالباً حلقة تدور بلا توقف أو استطلاعاً بلا انتظار. حلّل أداءه (perf top -p <pid> أو أداة التحليل الخاصة بلغة التطبيق).",
				EN: "A flat, I/O-free CPU line usually means a busy loop or polling with no sleep. Profile it (perf top -p <pid>, or the runtime's profiler).",
			})
	}

	if st.Span >= 12*time.Hour && st.MaxCPUPct < 0.5 && len(in.Group.Ports) == 0 && st.MaxAnonBytes >= 200*mib {
		add(RuleIdleHog, model.VerdictWasteful,
			model.Text{
				AR: fmt.Sprintf("يحجز %s من الذاكرة، وأعلى استهلاك له للمعالج %.2f%% خلال %s، ولا يستمع على أي منفذ", bytes(st.MaxAnonBytes), st.MaxCPUPct, arDuration(st.Span)),
				EN: fmt.Sprintf("holds %s of memory but peaked at %.2f%% CPU in %s and listens on no port", bytes(st.MaxAnonBytes), st.MaxCPUPct, hours(st.Span)),
			},
			model.Text{
				AR: "إن لم يعتمد عليه شيء فأوقفه وعطّله، وإلا فانظر هل يمكن تشغيله عند الحاجة فقط (socket activation أو timer).",
				EN: "If nothing depends on it, stop and disable it; otherwise check whether it can run on demand (socket activation or a timer).",
			})
	}

	if in.Unit != nil && in.Unit.MemoryMaxBytes > 0 && st.Span >= 24*time.Hour-time.Minute && float64(st.MaxAnonBytes) < 0.25*float64(in.Unit.MemoryMaxBytes) {
		share := float64(st.MaxAnonBytes) / float64(in.Unit.MemoryMaxBytes) * 100
		add(RuleOverProvisioned, model.VerdictWasteful,
			model.Text{
				AR: fmt.Sprintf("حد MemoryMax هو %s، لكن أعلى ذاكرة محجوزة خلال %s كانت %s (%.0f%%)", bytes(in.Unit.MemoryMaxBytes), arDuration(st.Span), bytes(st.MaxAnonBytes), share),
				EN: fmt.Sprintf("MemoryMax is %s but peak anon over %s was %s (%.0f%%)", bytes(in.Unit.MemoryMaxBytes), hours(st.Span), bytes(st.MaxAnonBytes), share),
			},
			model.Text{
				AR: "الحد يحجز مساحة لا يستخدمها أحد. اخفض MemoryMax إلى نحو ضعف أعلى قيمة رُصدت.",
				EN: "The limit reserves headroom nobody uses; lower MemoryMax to about 2x the observed peak.",
			})
	}

	if st.Span >= 6*time.Hour && st.FDSlope.R2 >= 0.8 && st.FDSlope.PerHour >= 50 {
		add(RuleFDLeak, model.VerdictLeaking,
			model.Text{
				AR: fmt.Sprintf("عدد الملفات المفتوحة يزيد %.0f في الساعة (R²=%.2f)، وهو الآن %d", st.FDSlope.PerHour, st.FDSlope.R2, in.Group.FDCount),
				EN: fmt.Sprintf("open file descriptors rise by %.0f/h (R²=%.2f), now %d", st.FDSlope.PerHour, st.FDSlope.R2, in.Group.FDCount),
			},
			model.Text{
				AR: "شيء يفتح ملفات أو اتصالات ولا يغلقها. راجع ls -l /proc/<pid>/fd لترى ما يتراكم.",
				EN: "Something opens files or sockets without closing them; check ls -l /proc/<pid>/fd for what accumulates.",
			})
	}

	anon := float64(in.Group.Mem.AnonBytes)
	if in.HostMemPressurePct >= 5 && st.AvgSwapBytes >= 64*mib && st.AvgSwapBytes >= 0.25*anon {
		add(RuleStarved, model.VerdictStarved,
			model.Text{
				AR: fmt.Sprintf("في المتوسط %s من ذاكرته في التبديل (swap)، وضغط الذاكرة على السيرفر %.1f%%", bytes(uint64(st.AvgSwapBytes)), in.HostMemPressurePct),
				EN: fmt.Sprintf("%s of its memory sits in swap (avg) while host memory pressure is %.1f%%", bytes(uint64(st.AvgSwapBytes)), in.HostMemPressurePct),
			},
			model.Text{
				AR: "ذاكرة السيرفر لا تكفي، وهذه الخدمة تدفع الثمن بطئاً. حرّر ذاكرة في مكان آخر أو أضف ذاكرة قبل ضبط الخدمة.",
				EN: "The host is short on RAM and this service pays for it in latency. Free memory elsewhere or add RAM before tuning the service.",
			})
	}

	if in.Unit != nil {
		reason := model.Text{
			AR: fmt.Sprintf("اقرأ السبب: journalctl -u %s -n 100 --no-pager", in.Unit.Name),
			EN: fmt.Sprintf("Read the reason: journalctl -u %s -n 100 --no-pager.", in.Unit.Name),
		}
		switch {
		case in.RestartsInWindow >= 3 || in.Unit.SubState == "auto-restart":
			add(RuleCrashLoop, model.VerdictUnstable,
				model.Text{
					AR: crashLoopAR(in.RestartsInWindow, in.Unit.ActiveState, in.Unit.SubState),
					EN: fmt.Sprintf("%d restarts in the last 24h, state %s/%s", in.RestartsInWindow, in.Unit.ActiveState, in.Unit.SubState),
				}, reason)
		case in.Unit.ActiveState == "failed":
			add(RuleUnitFailed, model.VerdictUnstable,
				model.Text{
					AR: fmt.Sprintf("الوحدة في حالة فشل (%s) ولا يُعاد تشغيلها", in.Unit.SubState),
					EN: fmt.Sprintf("unit is in failed state (%s) and is not restarting", in.Unit.SubState),
				}, reason)
		}
	}
	return out
}

func crashLoopAR(restarts int, active, sub string) string {
	if restarts == 0 {
		return fmt.Sprintf("يحاول النظام إعادة تشغيلها تلقائياً، والحالة %s/%s", active, sub)
	}
	return fmt.Sprintf("أُعيد تشغيلها %s في آخر 24 ساعة، والحالة %s/%s", arCount(restarts, "مرة واحدة", "مرتين", "مرات", "مرة"), active, sub)
}

func WorstVerdict(findings []model.Finding) model.Verdict {
	rank := map[model.Verdict]int{model.VerdictOK: 0, model.VerdictWasteful: 1, model.VerdictStarved: 2, model.VerdictLeaking: 3, model.VerdictUnstable: 4}
	worst := model.VerdictOK
	for _, f := range findings {
		if rank[f.Verdict] > rank[worst] {
			worst = f.Verdict
		}
	}
	return worst
}

func bytes(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30))
	case b >= mib:
		return fmt.Sprintf("%.0f MiB", float64(b)/mib)
	default:
		return fmt.Sprintf("%d KiB", b/1024)
	}
}

func hours(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%.0fm", d.Minutes())
	}
	if d%time.Hour == 0 {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%.1fh", d.Hours())
}
