package analyze

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestSecurityInsights_FullPosture(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	apps := []model.App{{ID: "pm2:old", Name: "old", State: model.AppStopped, Domains: []model.AppDomain{{Name: "old.example.com"}}}}
	p := model.Posture{At: now, SitesAt: now, CertRenews: true, CertRenewer: "certbot",
		Sites: []model.SiteCheck{
			{Domain: "ok.example.com", OK: true, TLS: &model.TLSCheck{NotAfter: now.Add(60 * 24 * time.Hour), DaysLeft: 60}},
			{Domain: "soon.example.com", OK: true, TLS: &model.TLSCheck{NotAfter: now.Add(2 * 24 * time.Hour), DaysLeft: 2}},
			{Domain: "wrong.example.com", Error: "tls", FailingFor: 3, TLS: &model.TLSCheck{Problem: "name_mismatch"}},
			{Domain: "down.example.com", Error: "http_5xx", Status: 502, FailingFor: 4, Since: now.Add(-20 * time.Minute)},
			{Domain: "blip.example.com", Error: "timeout", FailingFor: 1},
			{Domain: "old.example.com", Error: "http_5xx", Status: 502, FailingFor: 9},
			{Domain: "gone.example.com", Error: "dns", FailingFor: 5},
			{Domain: "internal.example.com", Error: "not_public", FailingFor: 9},
		},
		Exposed:  []model.ExposedPort{{Port: 22, Name: "SSH", Kind: "ssh"}, {Port: 443, Name: "HTTPS", Kind: "web"}, {Port: 3306, Name: "MySQL", Kind: "database", Address: "0.0.0.0"}, {Port: 6379, Name: "Redis", Kind: "cache", Address: "::"}},
		Firewall: model.FirewallState{Known: true},
		SSH:      model.SSHState{ConfigKnown: true, PasswordLogin: true, RootLogin: "yes", LogKnown: true, Failed24h: 950, TopSources: []model.LoginSource{{Address: "203.0.113.9", Count: 900}}, NewLogins: []model.LoginSource{{Address: "192.0.2.77", Count: 1}}},
		Updates:  model.UpdateState{Known: true, Pending: 30, Security: 12, RebootRequired: true, OS: "Ubuntu 20.04.6 LTS", EOL: now.Add(-24 * time.Hour), EOLKnown: true},
		Backups: model.BackupState{Files: 3, Targets: []model.BackupTarget{
			{Kind: "site", Name: "fresh.example.com", Count: 2, LastAt: now.Add(-24 * time.Hour), LastBytes: 100, PrevBytes: 90},
			{Kind: "site", Name: "stale.example.com", Count: 1, LastAt: now.Add(-30 * 24 * time.Hour)},
			{Kind: "database", Name: "shop", Count: 0},
			{Kind: "database", Name: "crm", Count: 2, LastAt: now.Add(-time.Hour), LastBytes: 10, PrevBytes: 900},
		}},
		Hygiene: []model.HygieneFinding{{Kind: model.HygieneEnvReadable, Path: "/www/wwwroot/shop/.env"}, {Kind: model.HygieneGitInRoot, Path: "/www/wwwroot/shop/.git"}},
	}
	by := map[string]model.Insight{}
	for _, i := range Insights(InsightsInput{Now: now, Apps: apps, Posture: p}) {
		by[i.Kind] = i
	}
	check := func(kind, severity string, items int, arContains string) {
		t.Helper()
		i, ok := by[kind]
		if !ok {
			t.Errorf("%s missing", kind)
			return
		}
		if i.Severity != severity || len(i.Items) != items || !strings.Contains(i.Title.AR+i.Why.AR+i.Action.AR, arContains) || i.Title.EN == "" || i.Action.EN == "" {
			t.Errorf("%s: severity %s items %d title %q", kind, i.Severity, len(i.Items), i.Title.AR)
		}
	}
	check(InsightSiteDown, model.SeverityCritical, 1, "موقع واحد لا يعمل")
	check(InsightSiteDNS, model.SeverityWarning, 1, "DNS")
	check(InsightCertExpiring, model.SeverityCritical, 1, "تجديداً تلقائياً")
	check(InsightCertProblem, model.SeverityCritical, 1, "غير سليمة")
	check(InsightExposed, model.SeverityWarning, 2, "127.0.0.1")
	check(InsightSSHPassword, model.SeverityWarning, 0, "950")
	check(InsightSSHRoot, model.SeverityWarning, 0, "root")
	check(InsightSSHNewLogin, model.SeverityWarning, 1, "عنوان جديد")
	check(InsightUpdates, model.SeverityWarning, 0, "12 تحديثاً أمنياً")
	check(InsightEOL, model.SeverityCritical, 0, "انتهى دعم")
	check(InsightNoBackup, model.SeverityWarning, 3, "بلا نسخة احتياطية حديثة")
	check(InsightHygiene, model.SeverityWarning, 2, "640")
	commands := map[string][]string{
		InsightSiteDown:     {"sudo nginx -t", "curl -sSI https://down.example.com"},
		InsightSiteDNS:      {"dig +short gone.example.com"},
		InsightCertExpiring: {"sudo certbot renew --dry-run", "curl -sSI https://soon.example.com"},
		InsightCertProblem:  {"curl -sSI https://wrong.example.com"},
		InsightExposed:      {"sudo ss -ltnp 'sport = :3306'", "sudo ss -ltnp 'sport = :6379'"},
		InsightSSHPassword:  {"sudo sshd -T | grep -Ei 'passwordauth|permitroot'"},
		InsightSSHRoot:      {"sudo sshd -T | grep -Ei 'passwordauth|permitroot'"},
		InsightHygiene:      {"sudo chmod 640 '/www/wwwroot/shop/.env'"},
	}
	for kind, want := range commands {
		if got := by[kind].Commands; !slices.Equal(got, want) {
			t.Errorf("%s commands %q, want %q", kind, got, want)
		}
	}
	if d := by[InsightSiteDown]; d.Items[0].Subject != "down.example.com" || !strings.Contains(d.Items[0].Detail.AR, "502") {
		t.Errorf("site down item %+v", d.Items)
	}
	p.Firewall = model.FirewallState{Known: true, Name: "ufw"}
	p.CertRenewer = "acme.sh"
	p.Sites = append(p.Sites, model.SiteCheck{Domain: "*.example.com", Error: "dns", FailingFor: 5}, model.SiteCheck{Domain: "_", Error: "dns", FailingFor: 5})
	for _, i := range SecurityInsights(now, p, apps) {
		for _, c := range i.Commands {
			if strings.Contains(c, "ufw") || strings.Contains(c, "certbot") || strings.Contains(c, "*") || strings.HasSuffix(c, " _") {
				t.Errorf("%s: %q does not fit this server", i.Kind, c)
			}
		}
	}
	p.Firewall = model.FirewallState{Known: true, Active: true, Name: "ufw"}
	for _, i := range SecurityInsights(now, p, apps) {
		if i.Kind == InsightExposed && (i.Severity != model.SeverityInfo || !strings.Contains(i.Why.AR, "ufw") || i.Commands[0] != "sudo ufw deny 3306") {
			t.Errorf("exposure behind an active firewall: %s %s %q", i.Severity, i.Why.AR, i.Commands)
		}
	}
}

func TestSecurityInsights_QuietAndUnknown(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	if got := SecurityInsights(now, model.Posture{}, nil); len(got) != 0 {
		t.Errorf("no posture yet: %+v", got)
	}
	quiet := model.Posture{At: now, SitesAt: now, Sites: []model.SiteCheck{{Domain: "a.example.com", OK: true}},
		SSH: model.SSHState{ConfigKnown: true, RootLogin: "prohibit-password"}, Updates: model.UpdateState{Known: true, EOLKnown: true, EOL: now.Add(900 * 24 * time.Hour)},
		Exposed: []model.ExposedPort{{Port: 443, Kind: "web"}}, Backups: model.BackupState{Files: 2, Targets: []model.BackupTarget{{Kind: "site", Name: "a.example.com", Count: 1, LastAt: now.Add(-time.Hour)}}}}
	if got := SecurityInsights(now, quiet, nil); len(got) != 0 {
		t.Errorf("a healthy server produced %+v", got)
	}
	none := model.Posture{At: now, Backups: model.BackupState{Targets: []model.BackupTarget{{Kind: "site", Name: "a.example.com"}}}}
	got := SecurityInsights(now, none, nil)
	if len(got) != 1 || got[0].Kind != InsightNoBackup || got[0].Confidence != 0.5 {
		t.Errorf("no backups anywhere: %+v", got)
	}
}

func TestExposure_NamesPortsAndApps(t *testing.T) {
	apps := []model.App{{ID: "pm2:api", Name: "api", GroupKeys: []string{"pm2:api"}}}
	groups := []model.Group{{Key: "pm2:api", Ports: []uint16{4000}}, {Key: "mysqld.service", Ports: []uint16{3306}}}
	got := Exposure([]ListenAddr{{Address: "0.0.0.0", Port: 4000, Public: true}, {Address: "::", Port: 4000, Public: true}, {Address: "127.0.0.1", Port: 5432}, {Address: "0.0.0.0", Port: 3306, Public: true}}, groups, apps)
	if len(got) != 2 || got[0].Name != "MySQL" || got[0].Kind != "database" || got[1].AppID != "pm2:api" || got[1].Name != "api" || got[1].Kind != "app" {
		t.Errorf("exposure %+v", got)
	}
}
