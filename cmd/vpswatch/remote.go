package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/web"
)

func publicHost(cfg config.Config) string {
	if !cfg.Web.Remote() {
		return ""
	}
	u, err := url.Parse(cfg.Web.PublicURL)
	if err != nil {
		return ""
	}
	return u.Host
}

func serveRemote(ctx context.Context, cfg config.Config, srv *web.Server) error {
	u, err := url.Parse(cfg.Web.PublicURL)
	if err != nil {
		return fmt.Errorf("web: public_url: %w", err)
	}
	tlsConfig, err := remoteTLS(cfg.Web.TLS)
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.Web.Listen)
	if err != nil {
		return fmt.Errorf("web: listen %s: %w", cfg.Web.Listen, err)
	}
	fmt.Fprintf(os.Stderr, "vpswatch web: %s mode on %s for %s\n", cfg.Web.Mode(), cfg.Web.Listen, cfg.Web.PublicURL)
	return web.ServeHTTP(ctx, ln, srv.RemoteHandler(u, cfg.Web.TrustedPrefixes()), tlsConfig)
}

func remoteTLS(t config.TLS) (*tls.Config, error) {
	switch {
	case t.ACMEDomain != "":
		m := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			HostPolicy: autocert.HostWhitelist(t.ACMEDomain),
			Cache:      autocert.DirCache(t.ACMECacheDir),
			Email:      t.ACMEEmail,
		}
		c := m.TLSConfig()
		c.MinVersion = tls.VersionTLS12
		return c, nil
	case t.CertFile != "":
		r := &certReloader{cert: t.CertFile, key: t.KeyFile}
		if _, err := r.get(nil); err != nil {
			return nil, err
		}
		return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: r.get, NextProtos: []string{"h2", "http/1.1"}}, nil
	}
	return nil, nil
}

type certReloader struct {
	cert, key string
	mu        sync.Mutex
	loaded    *tls.Certificate
	mod       time.Time
}

func (r *certReloader) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fi, err := os.Stat(r.cert)
	if err != nil {
		if r.loaded != nil {
			return r.loaded, nil
		}
		return nil, fmt.Errorf("web: tls cert: %w", err)
	}
	if r.loaded != nil && !fi.ModTime().After(r.mod) {
		return r.loaded, nil
	}
	c, err := tls.LoadX509KeyPair(r.cert, r.key)
	if err != nil {
		if r.loaded != nil {
			return r.loaded, nil
		}
		return nil, fmt.Errorf("web: tls cert: %w", err)
	}
	r.loaded, r.mod = &c, fi.ModTime()
	return r.loaded, nil
}

func launchRequest(ctx context.Context, cfg config.Config, cmd string) (*bufio.Reader, net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", cfg.Web.LaunchSocketPath)
	if err != nil {
		return nil, nil, fmt.Errorf("is vpswatch-web running and are you in the vpswatch group? %w", err)
	}
	if _, err := fmt.Fprintln(conn, cmd); err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	return bufio.NewReader(conn), conn, nil
}

func cmdLogin(ctx context.Context, args []string) error {
	cfg, err := parseWithConfig("login", args, nil)
	if err != nil {
		return err
	}
	if !cfg.Web.Remote() {
		return errors.New("login: remote access is off. Use \"vpswatch open user@host\" from your laptop, or set web.listen and web.public_url")
	}
	r, conn, err := launchRequest(ctx, cfg, "login")
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	defer func() { _ = conn.Close() }()
	line, err := r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	tok, ok := strings.CutPrefix(strings.TrimSpace(line), "token ")
	if !ok {
		return fmt.Errorf("login: %s", strings.TrimSpace(line))
	}
	base := strings.TrimSuffix(cfg.Web.PublicURL, "/")
	fmt.Printf("%s/?t=%s\n", base, tok)
	fmt.Fprintf(os.Stderr, "single use, valid for %s\n", cfg.Web.LoginTTL)
	return nil
}

func cmdSessions(ctx context.Context, args []string) error {
	revoke := len(args) > 0 && args[0] == "revoke"
	if revoke {
		args = args[1:]
	}
	cfg, err := parseWithConfig("sessions", args, nil)
	if err != nil {
		return err
	}
	if revoke {
		r, conn, err := launchRequest(ctx, cfg, "revoke-all")
		if err != nil {
			return fmt.Errorf("sessions: %w", err)
		}
		defer func() { _ = conn.Close() }()
		line, _ := r.ReadString('\n')
		fmt.Println(strings.TrimSpace(strings.Replace(line, "ok", "revoked", 1)))
		return nil
	}
	r, conn, err := launchRequest(ctx, cfg, "sessions")
	if err != nil {
		return fmt.Errorf("sessions: %w", err)
	}
	defer func() { _ = conn.Close() }()
	var list []web.SessionInfo
	if err := json.NewDecoder(r).Decode(&list); err != nil {
		return fmt.Errorf("sessions: %w", err)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tKIND\tHOST\tSTARTED\tLAST SEEN")
	for _, s := range list {
		kind := "ssh"
		if s.Remote {
			kind = "remote"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.ID, kind, s.Host, s.CreatedAt.Format(time.DateTime), s.LastSeen.Format(time.DateTime))
	}
	return tw.Flush()
}
