package analyze

import (
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	RuleDiskFull     = "disk_full"
	RuleDiskCritical = "disk_critical"

	diskFullPct     = 90
	diskCriticalPct = 95

	HostGroupPrefix = "host:"
)

func DiskFindings(disks []model.DiskUsage, now time.Time) map[string][]model.Finding {
	out := map[string][]model.Finding{}
	for _, d := range disks {
		key := HostGroupPrefix + d.Mount
		out[key] = nil
		bytesPct, inodePct := d.UsedPct(), d.InodesUsedPct()
		worst, what, whatAR := bytesPct, "space", "المساحة"
		if inodePct > worst {
			worst, what, whatAR = inodePct, "inodes", "الملفات (inodes)"
		}
		rule := ""
		switch {
		case worst >= diskCriticalPct:
			rule = RuleDiskCritical
		case worst >= diskFullPct:
			rule = RuleDiskFull
		default:
			continue
		}
		out[key] = []model.Finding{{
			GroupKey: key, Rule: rule, Verdict: model.VerdictStarved, FirstSeen: now, LastSeen: now,
			Evidence: model.Text{
				AR: fmt.Sprintf("%s مستخدمة بنسبة %.1f%% على %s (%s، والمتاح %s)", whatAR, worst, d.Mount, d.Device, humanBytes(d.AvailBytes)),
				EN: fmt.Sprintf("%s %.1f%% used on %s (%s, %s free)", what, worst, d.Mount, d.Device, humanBytes(d.AvailBytes)),
			},
			Advice: model.Text{
				AR: "راجع صفحة الملفات بحثاً عن ملفات لا حاجة لها تحت هذا المسار، ودوّر السجلات، وانقل النسخ الاحتياطية خارج السيرفر.",
				EN: "check File Audit for waste under this mount; rotate logs and move backups off-host",
			},
		}}
	}
	return out
}

func humanBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}
