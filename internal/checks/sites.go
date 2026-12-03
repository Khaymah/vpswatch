package checks

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/netguard"
)

const (
	MaxSites    = 60
	siteTimeout = 10 * time.Second

	ErrDNS     = "dns"
	ErrPrivate = "not_public"
	ErrTimeout = "timeout"
	ErrRefused = "refused"
	ErrTLS     = "tls"
	ErrConnect = "connect"
	ErrHTTP    = "http_5xx"

	TLSExpired   = "expired"
	TLSMismatch  = "name_mismatch"
	TLSUntrusted = "untrusted"
)

var hostRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,24}$`)

type Target struct {
	Domain string
	TLS    bool
}

func (t Target) URL() string {
	if t.TLS {
		return "https://" + t.Domain + "/"
	}
	return "http://" + t.Domain + "/"
}

func listensTLS(v model.Vhost) bool {
	for _, l := range v.Listen {
		if strings.Contains(l, "ssl") || strings.HasPrefix(l, "443") || strings.Contains(l, ":443") {
			return true
		}
	}
	return false
}

func Targets(vhosts []model.Vhost) []Target {
	byDomain := map[string]Target{}
	for _, v := range vhosts {
		for _, name := range v.ServerNames {
			d := strings.ToLower(strings.TrimSuffix(name, "."))
			if _, err := netip.ParseAddr(d); err == nil || !hostRe.MatchString(d) || strings.HasSuffix(d, ".local") || strings.HasSuffix(d, ".localhost") {
				continue
			}
			t := byDomain[d]
			t.Domain, t.TLS = d, t.TLS || listensTLS(v)
			byDomain[d] = t
		}
	}
	out := make([]Target, 0, len(byDomain))
	for _, t := range byDomain {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Domain < out[j].Domain })
	if len(out) > MaxSites {
		out = out[:MaxSites]
	}
	return out
}

func SiteClient() *http.Client {
	return &http.Client{
		Timeout: siteTimeout,
		Transport: &http.Transport{Proxy: nil, DialContext: netguard.Dialer(6 * time.Second).DialContext, TLSHandshakeTimeout: 6 * time.Second,
			ResponseHeaderTimeout: 8 * time.Second, DisableKeepAlives: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func tlsOf(cert *x509.Certificate, now time.Time, problem string) *model.TLSCheck {
	if cert == nil {
		return &model.TLSCheck{Problem: problem}
	}
	return &model.TLSCheck{NotAfter: cert.NotAfter, DaysLeft: int(cert.NotAfter.Sub(now).Hours() / 24), Issuer: model.PlainText(cert.Issuer.CommonName, 80), Problem: problem}
}

func classify(err error, now time.Time) (code string, t *model.TLSCheck) {
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var unknown x509.UnknownAuthorityError
	var dns *net.DNSError
	var netErr net.Error
	switch {
	case errors.Is(err, netguard.ErrPrivateAddress):
		return ErrPrivate, nil
	case errors.As(err, &host):
		return ErrTLS, tlsOf(host.Certificate, now, TLSMismatch)
	case errors.As(err, &invalid):
		problem := TLSUntrusted
		if invalid.Reason == x509.Expired {
			problem = TLSExpired
		}
		return ErrTLS, tlsOf(invalid.Cert, now, problem)
	case errors.As(err, &unknown):
		return ErrTLS, tlsOf(unknown.Cert, now, TLSUntrusted)
	case errors.As(err, &dns):
		return ErrDNS, nil
	case errors.As(err, &netErr) && netErr.Timeout():
		return ErrTimeout, nil
	case strings.Contains(err.Error(), "connection refused"):
		return ErrRefused, nil
	case strings.Contains(err.Error(), "tls:") || strings.Contains(err.Error(), "x509:"):
		return ErrTLS, &model.TLSCheck{Problem: TLSUntrusted}
	}
	return ErrConnect, nil
}

func CheckSite(ctx context.Context, c *http.Client, t Target, now time.Time) model.SiteCheck {
	out := model.SiteCheck{Domain: t.Domain, URL: t.URL(), At: now}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, out.URL, nil)
	if err != nil {
		out.Error = ErrConnect
		return out
	}
	req.Header.Set("User-Agent", "vpswatch-check")
	start := time.Now()
	resp, err := c.Do(req)
	out.Millis = int(time.Since(start).Milliseconds())
	if err != nil {
		out.Error, out.TLS = classify(err, now)
		return out
	}
	_ = resp.Body.Close()
	out.Status = resp.StatusCode
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		out.TLS = tlsOf(resp.TLS.PeerCertificates[0], now, "")
	}
	if resp.StatusCode >= 500 {
		out.Error = ErrHTTP
		return out
	}
	out.OK = true
	return out
}
