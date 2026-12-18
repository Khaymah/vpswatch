package analyze

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	InsightSiteDown     = "site_down"
	InsightSiteDNS      = "site_dns"
	InsightCertExpiring = "cert_expiring"
	InsightCertProblem  = "cert_problem"
	InsightExposed      = "exposed_ports"
	InsightSSHPassword  = "ssh_password_login" // allow-secret
	InsightSSHRoot      = "ssh_root_login"
	InsightSSHNewLogin  = "ssh_new_login"
	InsightUpdates      = "updates_pending"
	InsightEOL          = "os_end_of_support"
	InsightNoBackup     = "no_backup"
	InsightHygiene      = "secrets_hygiene"

	certWarnDays    = 14
	certUrgentDays  = 3
	backupMaxAge    = 8 * 24 * time.Hour
	eolWarn         = 90 * 24 * time.Hour
	noisyFailedSSH  = 200
	siteFailsBefore = 2
)

type ListenAddr struct {
	Address string
	Port    uint16
	Public  bool
}

type portInfo struct{ name, kind string }

var knownPorts = map[uint16]portInfo{
	22: {"SSH", "ssh"}, 80: {"HTTP", "web"}, 443: {"HTTPS", "web"}, 21: {"FTP", "ftp"}, 25: {"SMTP", "mail"}, 465: {"SMTP", "mail"}, 587: {"SMTP", "mail"},
	110: {"POP3", "mail"}, 143: {"IMAP", "mail"}, 993: {"IMAP", "mail"}, 995: {"POP3", "mail"}, 53: {"DNS", "dns"},
	3306: {"MySQL", "database"}, 5432: {"PostgreSQL", "database"}, 27017: {"MongoDB", "database"}, 9200: {"Elasticsearch", "database"}, 5984: {"CouchDB", "database"},
	6379: {"Redis", "cache"}, 11211: {"Memcached", "cache"}, 2375: {"Docker API", "admin"}, 9000: {"PHP-FPM", "admin"}, 8888: {"aaPanel", "panel"}, 7800: {"aaPanel", "panel"},
}

var riskyKinds = map[string]bool{"database": true, "cache": true, "admin": true}

func Exposure(listens []ListenAddr, groups []model.Group, apps []model.App) []model.ExposedPort {
	groupOf := map[uint16]string{}
	for _, g := range groups {
		for _, p := range g.Ports {
			groupOf[p] = g.Key
		}
	}
	appOf := AppOfGroup(apps)
	names := map[string]string{}
	for _, a := range apps {
		names[a.ID] = a.Name
	}
	seen := map[uint16]bool{}
	out := []model.ExposedPort{}
	for _, l := range listens {
		if !l.Public || seen[l.Port] {
			continue
		}
		seen[l.Port] = true
		e := model.ExposedPort{Port: l.Port, Address: l.Address, Kind: "app"}
		if k, ok := knownPorts[l.Port]; ok {
			e.Name, e.Kind = k.name, k.kind
		}
		if id := appOf[groupOf[l.Port]]; id != "" {
			e.AppID = id
			if e.Name == "" {
				e.Name = names[id]
			}
		}
		if e.Name == "" {
			e.Name = subjectOf(groupOf[l.Port])
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

func siteReason(s model.SiteCheck) model.Text {
	switch s.Error {
	case "http_5xx":
		return model.Text{AR: fmt.Sprintf("يرد بخطأ %d", s.Status), EN: fmt.Sprintf("answers with error %d", s.Status)}
	case "timeout":
		return model.Text{AR: "لا يرد في الوقت المحدد", EN: "does not answer in time"}
	case "refused":
		return model.Text{AR: "السيرفر يرفض الاتصال", EN: "the connection is refused"}
	}
	return model.Text{AR: "تعذّر الاتصال به", EN: "cannot be reached"}
}

func brokenDomains(apps []model.App) map[string]bool {
	out := map[string]bool{}
	for _, a := range apps {
		if a.State != model.AppBroken && a.State != model.AppStopped {
			continue
		}
		for _, d := range a.Domains {
			out[d.Name] = true
		}
	}
	return out
}

func siteInsights(now time.Time, p model.Posture, apps []model.App) []model.Insight {
	known := brokenDomains(apps)
	down := model.Insight{Kind: InsightSiteDown, Severity: model.SeverityCritical, Confidence: 0.85, Commands: []string{"sudo nginx -t"}}
	dns := model.Insight{Kind: InsightSiteDNS, Severity: model.SeverityWarning, Confidence: 0.7}
	expiring := model.Insight{Kind: InsightCertExpiring, Severity: model.SeverityWarning, Confidence: 0.95}
	if p.CertRenewer == "certbot" {
		expiring.Commands = []string{"sudo certbot renew --dry-run"}
	}
	problem := model.Insight{Kind: InsightCertProblem, Severity: model.SeverityCritical, Confidence: 0.9}
	for _, s := range p.Sites {
		item := model.InsightItem{Subject: s.Domain, Since: s.Since}
		switch {
		case s.TLS != nil && (s.TLS.Problem == "name_mismatch" || s.TLS.Problem == "untrusted"):
			item.Detail = model.Text{AR: "الشهادة غير موثوقة عند المتصفحات", EN: "browsers do not trust the certificate"}
			if s.TLS.Problem == "name_mismatch" {
				item.Detail = model.Text{AR: "الشهادة صادرة لاسم موقع آخر", EN: "the certificate was issued for another name"}
			}
			problem.Items = append(problem.Items, item)
			siteCommand(&problem, "curl -sSI https://%s", s.Domain)
		case s.TLS != nil && !s.TLS.NotAfter.IsZero() && s.TLS.DaysLeft <= certWarnDays:
			if s.TLS.DaysLeft <= 0 || s.TLS.Problem == "expired" {
				item.Detail = model.Text{AR: "انتهت الشهادة، والمتصفحات تعرض تحذيراً للزوار", EN: "the certificate has expired and browsers warn visitors"}
				expiring.Severity = model.SeverityCritical
			} else {
				item.Detail = model.Text{AR: "تنتهي الشهادة خلال " + arDuration(time.Duration(s.TLS.DaysLeft)*24*time.Hour), EN: fmt.Sprintf("the certificate expires in %d days", s.TLS.DaysLeft)}
				if s.TLS.DaysLeft <= certUrgentDays {
					expiring.Severity = model.SeverityCritical
				}
			}
			expiring.Items = append(expiring.Items, item)
			siteCommand(&expiring, "curl -sSI https://%s", s.Domain)
		case s.OK || s.FailingFor < siteFailsBefore || s.Error == "not_public" || known[s.Domain]:
		case s.Error == "dns":
			item.Detail = model.Text{AR: "الدومين لا يشير إلى أي عنوان", EN: "the domain does not resolve to any address"}
			dns.Items = append(dns.Items, item)
			siteCommand(&dns, "dig +short %s", s.Domain)
		case s.Error != "tls":
			item.Detail = join(siteReason(s), sinceText(now, s.Since, true), " ", " ")
			down.Items = append(down.Items, item)
			siteCommand(&down, "curl -sSI https://%s", s.Domain)
		}
	}
	var out []model.Insight
	if n := len(down.Items); n > 0 {
		down.Title = model.Text{AR: arCount(n, "موقع واحد لا يعمل", "موقعان لا يعملان", "مواقع لا تعمل", "موقعاً لا يعمل"), EN: fmt.Sprintf("%d site(s) are not working", n)}
		down.Why = model.Text{AR: "طلبنا الصفحة الرئيسية لهذه المواقع من السيرفر نفسه ولم نحصل على رد سليم.", EN: "We requested the home page of these sites from the server itself and did not get a healthy answer."}
		down.Action = model.Text{AR: "افتح صفحة التطبيق المرتبط بالموقع لترى حالته، وراجع إعداد الموقع في nginx.", EN: "Open the app behind the site to see its state, and review the site's nginx configuration."}
		out = append(out, down)
	}
	if n := len(dns.Items); n > 0 {
		dns.Title = model.Text{AR: arCount(n, "دومين واحد لا يشير", "دومينان لا يشيران", "دومينات لا تشير", "دوميناً لا يشير") + " إلى أي سيرفر", EN: fmt.Sprintf("%d domain(s) do not point anywhere", n)}
		dns.Why = model.Text{AR: "هذه الدومينات موجودة في إعدادات nginx لكن ليس لها عنوان في الـ DNS، فلا يصل إليها أحد.", EN: "These domains exist in nginx but have no DNS record, so nobody can reach them."}
		dns.Action = model.Text{AR: "أضف سجل الـ DNS إن كنت تحتاج الموقع، أو احذف الموقع من لوحة التحكم.", EN: "Add the DNS record if you need the site, or remove the site from your panel."}
		out = append(out, dns)
	}
	if n := len(expiring.Items); n > 0 {
		expiring.Title = model.Text{AR: arCount(n, "شهادة واحدة تنتهي", "شهادتان تنتهيان", "شهادات تنتهي", "شهادة تنتهي") + " قريباً", EN: fmt.Sprintf("%d certificate(s) expire soon", n)}
		expiring.Why = model.Text{AR: "بعد انتهاء الشهادة تعرض المتصفحات صفحة تحذير، ويتوقف أغلب الزوار عن الدخول.", EN: "Once a certificate expires browsers show a warning page and most visitors leave."}
		expiring.Action = model.Text{AR: "جدّد الشهادة من لوحة التحكم، وفعّل التجديد التلقائي.", EN: "Renew the certificate from your panel and turn on automatic renewal."}
		if p.CertRenews {
			expiring.Action = model.Text{AR: "وجدنا تجديداً تلقائياً على السيرفر لكنه لم يجدّد هذه الشهادات. راجع سجل التجديد.", EN: "Automatic renewal exists on the server but did not renew these. Check the renewal log."}
		}
		out = append(out, expiring)
	}
	if n := len(problem.Items); n > 0 {
		problem.Title = model.Text{AR: arCount(n, "موقع واحد شهادته", "موقعان شهادتهما", "مواقع شهاداتها", "موقعاً شهادته") + " غير سليمة", EN: fmt.Sprintf("%d site(s) have a broken certificate", n)}
		problem.Why = model.Text{AR: "المتصفحات ترفض هذه الشهادات وتعرض تحذيراً أمنياً للزوار.", EN: "Browsers reject these certificates and show visitors a security warning."}
		problem.Action = model.Text{AR: "أصدر شهادة جديدة باسم الموقع الصحيح من لوحة التحكم.", EN: "Issue a new certificate for the right site name from your panel."}
		out = append(out, problem)
	}
	return out
}

func exposedInsight(p model.Posture) (model.Insight, bool) {
	i := model.Insight{Kind: InsightExposed, Severity: model.SeverityWarning, Confidence: 0.8}
	var ports []string
	for _, e := range p.Exposed {
		if !riskyKinds[e.Kind] {
			continue
		}
		i.Items = append(i.Items, model.InsightItem{Subject: e.Name, AppID: e.AppID,
			Detail: model.Text{AR: fmt.Sprintf("يستمع على المنفذ %d لكل العناوين وليس للسيرفر فقط", e.Port), EN: fmt.Sprintf("listens on port %d for every address, not only this server", e.Port)}})
		i.Technical = append(i.Technical, fmt.Sprintf("%s:%d", e.Address, e.Port))
		ports = append(ports, strconv.Itoa(int(e.Port)))
	}
	if p.Firewall.Active && p.Firewall.Name == "ufw" {
		for _, port := range ports {
			addCommand(&i, "sudo ufw deny %s", port)
		}
	}
	for _, port := range ports {
		addCommand(&i, "sudo ss -ltnp 'sport = :%s'", port)
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{AR: arCount(n, "خدمة داخلية واحدة مفتوحة", "خدمتان داخليتان مفتوحتان", "خدمات داخلية مفتوحة", "خدمة داخلية مفتوحة") + " على الشبكة", EN: fmt.Sprintf("%d internal service(s) listen on the network", n)}
	i.Why = model.Text{AR: "قواعد البيانات والخدمات الداخلية يجب أن تستمع للسيرفر نفسه فقط. إن وصل إليها أحد من الخارج فقد يقرأ بياناتك.", EN: "Databases and internal services should listen only for the server itself. If someone reaches them from outside they may read your data."}
	i.Action = model.Text{AR: "اجعل الخدمة تستمع على 127.0.0.1 في إعداداتها، أو أغلق المنفذ في الـ firewall.", EN: "Bind the service to 127.0.0.1 in its settings, or close the port in the firewall."}
	if p.Firewall.Active {
		i.Severity, i.Confidence = model.SeverityInfo, 0.5
		i.Why = model.Text{AR: i.Why.AR + " الـ firewall (" + p.Firewall.Name + ") مفعّل، لكننا لا نقرأ قواعده، فتأكد أنه يغلق هذه المنافذ.", EN: i.Why.EN + " The firewall (" + p.Firewall.Name + ") is active, but we do not read its rules, so make sure it blocks these ports."}
	}
	return i, true
}

func sshInsights(p model.Posture) []model.Insight {
	var out []model.Insight
	s := p.SSH
	check := func() []string { return []string{"sudo sshd -T | grep -Ei 'passwordauth|permitroot'"} }
	if s.ConfigKnown && s.PasswordLogin {
		i := model.Insight{Kind: InsightSSHPassword, Severity: model.SeverityInfo, Confidence: 0.8,
			Title:    model.Text{AR: "الدخول إلى السيرفر بكلمة السر ما زال مفعّلاً", EN: "Password login to the server is still on"},
			Why:      model.Text{AR: "كلمات السر يمكن تخمينها بالتجربة المتكررة، أما مفتاح SSH فلا.", EN: "Passwords can be guessed by repeated tries; an SSH key cannot."},
			Action:   model.Text{AR: "تأكد أن الدخول بالمفتاح يعمل، ثم عطّل PasswordAuthentication في إعدادات SSH وأعد تشغيلها.", EN: "Make sure key login works, then turn PasswordAuthentication off in the SSH settings and restart it."},
			Commands: check(),
		}
		if s.LogKnown && s.Failed24h > 0 {
			i.Why = model.Text{AR: fmt.Sprintf("في آخر 24 ساعة حاول أحدهم الدخول %d مرة وفشل. ", s.Failed24h) + i.Why.AR, EN: fmt.Sprintf("In the last 24 hours there were %d failed login attempts. ", s.Failed24h) + i.Why.EN}
			if s.Failed24h >= noisyFailedSSH {
				i.Severity = model.SeverityWarning
			}
			for _, src := range s.TopSources {
				i.Technical = append(i.Technical, fmt.Sprintf("%s: %d", src.Address, src.Count))
			}
		}
		out = append(out, i)
	}
	if s.ConfigKnown && s.RootLogin == "yes" {
		out = append(out, model.Insight{Kind: InsightSSHRoot, Severity: model.SeverityWarning, Confidence: 0.8,
			Title:    model.Text{AR: "حساب root يستطيع الدخول بكلمة السر", EN: "The root account can log in with a password"},
			Why:      model.Text{AR: "root هو أول اسم يجرّبه المهاجمون، ومن يدخل به يملك السيرفر كله.", EN: "root is the first name attackers try, and whoever logs in as root owns the whole server."},
			Action:   model.Text{AR: "اجعل PermitRootLogin بقيمة prohibit-password أو no في إعدادات SSH، وادخل بمستخدم عادي مع sudo.", EN: "Set PermitRootLogin to prohibit-password or no in the SSH settings and use a normal user with sudo."},
			Commands: check(),
		})
	}
	if len(s.NewLogins) > 0 {
		i := model.Insight{Kind: InsightSSHNewLogin, Severity: model.SeverityWarning, Confidence: 0.7,
			Title:  model.Text{AR: "دخول ناجح إلى السيرفر من عنوان جديد", EN: "A successful login from a new address"},
			Why:    model.Text{AR: "هذا العنوان لم يدخل إلى السيرفر من قبل منذ بدأنا المراقبة.", EN: "This address has not logged in before since monitoring started."},
			Action: model.Text{AR: "إن كان هذا أنت (شبكة جديدة أو جهاز جديد) فلا شيء مطلوب. وإن لم يكن، غيّر كلمات السر وراجع المفاتيح المسموح بها فوراً.", EN: "If this was you (a new network or device) nothing is needed. If not, change passwords and review the allowed keys now."},
		}
		for _, l := range s.NewLogins {
			i.Items = append(i.Items, model.InsightItem{Subject: l.Address})
		}
		out = append(out, i)
	}
	return out
}

func updateCommand(manager string) string {
	switch manager {
	case "dnf":
		return "sudo dnf upgrade --security"
	case "yum":
		return "sudo yum update --security"
	case "apk":
		return "sudo apk upgrade"
	}
	return "sudo apt update && sudo apt upgrade"
}

func updateInsights(now time.Time, p model.Posture) []model.Insight {
	var out []model.Insight
	u := p.Updates
	if (u.Known && u.Security > 0) || u.RebootRequired || u.KernelNewer {
		i := model.Insight{Kind: InsightUpdates, Severity: model.SeverityInfo, Confidence: 0.9}
		switch {
		case u.Known && u.Security > 0:
			i.Severity = model.SeverityWarning
			i.Title = model.Text{AR: arCount(u.Security, "تحديث أمني واحد ينتظر", "تحديثان أمنيان ينتظران", "تحديثات أمنية تنتظر", "تحديثاً أمنياً ينتظر") + " التثبيت", EN: fmt.Sprintf("%d security update(s) are waiting", u.Security)}
			i.Why = model.Text{AR: "هذه التحديثات تسدّ ثغرات معروفة في برامج النظام.", EN: "These updates close known holes in system software."}
			i.Action = model.Text{AR: "ثبّت التحديثات في وقت هادئ، بعد أخذ نسخة احتياطية.", EN: "Install the updates at a quiet time, after taking a backup."}
			i.Commands = []string{updateCommand(u.Manager)}
		default:
			i.Title = model.Text{AR: "السيرفر يحتاج إعادة تشغيل ليكتمل تحديث سابق", EN: "The server needs a reboot to finish an earlier update"}
			i.Why = model.Text{AR: "تم تثبيت نسخة أحدث من نواة النظام أو مكتباته، ولن تعمل إلا بعد إعادة التشغيل.", EN: "A newer kernel or core library was installed and takes effect only after a reboot."}
			i.Action = model.Text{AR: "أعد تشغيل السيرفر في وقت هادئ.", EN: "Reboot the server at a quiet time."}
		}
		if (u.RebootRequired || u.KernelNewer) && u.Known && u.Security > 0 {
			i.Action = model.Text{AR: i.Action.AR + " والسيرفر يحتاج إعادة تشغيل بعدها.", EN: i.Action.EN + " The server also needs a reboot afterwards."}
		}
		out = append(out, i)
	}
	if u.EOLKnown && u.EOL.Sub(now) < eolWarn {
		i := model.Insight{Kind: InsightEOL, Severity: model.SeverityWarning, Confidence: 0.8,
			Title:  model.Text{AR: "دعم " + u.OS + " ينتهي خلال " + arDuration(u.EOL.Sub(now)), EN: "Support for " + u.OS + " ends in " + fmt.Sprintf("%d days", int(u.EOL.Sub(now).Hours()/24))},
			Why:    model.Text{AR: "بعد نهاية الدعم لا تصدر تحديثات أمنية لهذا الإصدار.", EN: "After the end of support this release gets no more security updates."},
			Action: model.Text{AR: "خطّط للترقية إلى إصدار أحدث من النظام، أو انقل المواقع إلى سيرفر بإصدار مدعوم.", EN: "Plan an upgrade to a newer release, or move the sites to a server with a supported one."},
		}
		if !u.EOL.After(now) {
			i.Severity = model.SeverityCritical
			i.Title = model.Text{AR: "انتهى دعم " + u.OS + " ولا تصله تحديثات أمنية", EN: u.OS + " is past its end of support and gets no security updates"}
		}
		out = append(out, i)
	}
	return out
}

func backupInsight(now time.Time, p model.Posture) (model.Insight, bool) {
	b := p.Backups
	i := model.Insight{Kind: InsightNoBackup, Severity: model.SeverityWarning, Confidence: 0.6}
	if b.Files == 0 && len(b.Tools) == 0 {
		if len(b.Targets) == 0 {
			return i, false
		}
		i.Confidence = 0.5
		i.Title = model.Text{AR: "لم نجد أي نسخ احتياطية على هذا السيرفر", EN: "No backups were found on this server"}
		i.Why = model.Text{AR: "بحثنا في مجلدات النسخ المعتادة وفي المهام المجدولة ولم نجد نسخاً ولا أداة نسخ. إن كانت نسخك تُحفظ خارج السيرفر فتجاهل هذا التنبيه.", EN: "We looked in the usual backup folders and scheduled jobs and found neither backups nor a backup tool. If your backups go off the server, ignore this."}
		i.Action = model.Text{AR: "فعّل النسخ الاحتياطي من لوحة التحكم للمواقع وقواعد البيانات، واحفظ نسخة خارج السيرفر.", EN: "Turn on backups for sites and databases from your panel, and keep a copy off the server."}
		return i, true
	}
	for _, t := range b.Targets {
		label := model.Text{AR: "الموقع", EN: "site"}
		if t.Kind == "database" {
			label = model.Text{AR: "قاعدة البيانات", EN: "database"}
		}
		switch {
		case t.Count == 0:
			i.Items = append(i.Items, model.InsightItem{Subject: t.Name, Detail: model.Text{AR: label.AR + ": لا توجد له نسخة", EN: label.EN + ": no backup found"}})
		case now.Sub(t.LastAt) > backupMaxAge:
			i.Items = append(i.Items, model.InsightItem{Subject: t.Name, Since: t.LastAt, Detail: join(model.Text{AR: label.AR + ": آخر نسخة", EN: label.EN + ": last backup"}, sinceText(now, t.LastAt, true), " ", " ")})
		case t.PrevBytes > 0 && t.LastBytes*2 < t.PrevBytes:
			i.Items = append(i.Items, model.InsightItem{Subject: t.Name, Since: t.LastAt, Bytes: t.LastBytes, Detail: model.Text{AR: label.AR + ": آخر نسخة أصغر من نصف السابقة، وقد تكون ناقصة", EN: label.EN + ": the last backup is under half the previous one and may be incomplete"}})
		}
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{AR: arCount(n, "عنصر واحد بلا نسخة احتياطية حديثة", "عنصران بلا نسخة احتياطية حديثة", "عناصر بلا نسخة احتياطية حديثة", "عنصراً بلا نسخة احتياطية حديثة"), EN: fmt.Sprintf("%d item(s) have no recent backup", n)}
	i.Why = model.Text{AR: "بحثنا عن ملف نسخة يحمل اسم الموقع أو قاعدة البيانات في مجلدات النسخ ولم نجد واحداً حديثاً.", EN: "We looked for a backup file named after the site or database in the backup folders and found no recent one."}
	i.Action = model.Text{AR: "راجع جدول النسخ الاحتياطي في لوحة التحكم وتأكد أنه يشمل هذه العناصر.", EN: "Review the backup schedule in your panel and make sure it covers these items."}
	return i, true
}

func hygieneInsight(p model.Posture) (model.Insight, bool) {
	i := model.Insight{Kind: InsightHygiene, Severity: model.SeverityWarning, Confidence: 0.75}
	for _, f := range p.Hygiene {
		detail := model.Text{AR: "ملف نسخة أو قاعدة بيانات داخل مجلد الموقع، وقد يستطيع أي زائر تنزيله", EN: "a backup or database file inside the site folder that any visitor may be able to download"}
		switch f.Kind {
		case model.HygieneEnvReadable:
			detail = model.Text{AR: "ملف إعدادات يحوي كلمات سر، ويستطيع أي مستخدم على السيرفر قراءته", EN: "a settings file with passwords that any user on the server can read"}
		case model.HygieneGitInRoot:
			detail = model.Text{AR: "مجلد git داخل مجلد الموقع، وقد يكشف كود الموقع وتاريخه للزوار", EN: "a git folder inside the site folder that may expose the code and its history to visitors"}
		}
		i.Items = append(i.Items, model.InsightItem{Subject: f.Path, Detail: detail})
		if f.Kind == model.HygieneEnvReadable {
			addCommand(&i, "sudo chmod 640 %s", f.Path)
		}
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{AR: arCount(n, "ملف واحد قد يكشف", "ملفان قد يكشفان", "ملفات قد تكشف", "ملفاً قد يكشف") + " أسرار مواقعك", EN: fmt.Sprintf("%d file(s) may expose your sites' secrets", n)}
	i.Why = model.Text{AR: "فحصنا أسماء الملفات وصلاحياتها فقط، ولم نقرأ محتواها.", EN: "We looked only at file names and permissions, not at their contents."}
	i.Action = model.Text{AR: "غيّر صلاحية ملفات .env إلى 640، وامنع الوصول إلى .git في nginx، وانقل النسخ خارج مجلد الموقع.", EN: "Set .env files to mode 640, block .git in nginx, and move backups out of the site folder."}
	return i, true
}

func SecurityInsights(now time.Time, p model.Posture, apps []model.App) []model.Insight {
	if p.At.IsZero() && p.SitesAt.IsZero() {
		return nil
	}
	out := siteInsights(now, p, apps)
	if p.At.IsZero() {
		return out
	}
	if i, ok := exposedInsight(p); ok {
		out = append(out, i)
	}
	out = append(out, sshInsights(p)...)
	out = append(out, updateInsights(now, p)...)
	if i, ok := backupInsight(now, p); ok {
		out = append(out, i)
	}
	if i, ok := hygieneInsight(p); ok {
		out = append(out, i)
	}
	return out
}
