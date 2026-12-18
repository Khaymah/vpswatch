package web

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

var allowedHost = regexp.MustCompile(`^127\.0\.0\.1:[0-9]{1,5}$`)

const remoteCookie = "__Host-vpswatch"

type site struct {
	remote  bool
	host    string
	secure  bool
	trusted []netip.Prefix
	limiter *attemptLimiter
}

func (st site) hostOK(h string) bool {
	if st.remote {
		return strings.EqualFold(h, st.host)
	}
	return allowedHost.MatchString(h)
}

func (st site) cookieName(host string) string {
	if !st.remote {
		_, port, _ := strings.Cut(host, ":")
		return "vpswatch_" + port
	}
	if st.secure {
		return remoteCookie
	}
	return "vpswatch"
}

type Agent interface {
	Call(ctx context.Context, method string, params, out any) error
}

type Server struct {
	agent    Agent
	sessions *Sessions
	mux      *http.ServeMux
	writes   *attemptLimiter
	now      func() time.Time
}

func New(agent Agent, sessions *Sessions) *Server {
	s := &Server{agent: agent, sessions: sessions, mux: http.NewServeMux(), writes: newAttemptLimiter(writesPerMinute, time.Minute), now: time.Now}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.secure(site{}, s.mux) }

func (s *Server) RemoteHandler(publicURL *url.URL, trusted []netip.Prefix) http.Handler {
	st := site{remote: true, host: publicURL.Host, secure: publicURL.Scheme == "https", trusted: trusted, limiter: newAttemptLimiter(10, time.Minute)}
	return s.secure(st, s.mux)
}

func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	return ServeHTTP(ctx, ln, s.Handler(), nil)
}

func ServeHTTP(ctx context.Context, ln net.Listener, h http.Handler, tlsConfig *tls.Config) error {
	hs := &http.Server{
		Handler:           h,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = hs.Shutdown(shutdownCtx)
	}()
	if tlsConfig != nil {
		ln = tls.NewListener(ln, tlsConfig)
	}
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("web: serve: %w", err)
	}
	return nil
}

func (s *Server) secure(st site, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if st.secure {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if !st.hostOK(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		write := r.Method == http.MethodPost && writePaths[r.URL.Path]
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !write {
			http.Error(w, "read-only", http.StatusMethodNotAllowed)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), remoteKey{}, st.remote))
		if token := r.URL.Query().Get("t"); token != "" && r.URL.Path == "/" {
			s.exchange(st, w, r, token)
			return
		}
		c, err := r.Cookie(st.cookieName(r.Host))
		if err != nil || !s.sessions.Valid(c.Value, r.Host, st.remote) {
			unauthorized(w, r)
			return
		}
		if write {
			actor, code, msg := s.allowWrite(st, r, c.Value)
			if code != 0 {
				writeError(w, code, msg)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxWriteBody)
			r = r.WithContext(context.WithValue(r.Context(), actorKey{}, actor))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) exchange(st site, w http.ResponseWriter, r *http.Request, token string) {
	ip := clientIP(r, st.trusted)
	if st.limiter != nil && !st.limiter.allow(ip, time.Now()) {
		slog.Warn("login attempts rate limited", "client_ip", ip)
		http.Error(w, "too many attempts", http.StatusTooManyRequests)
		return
	}
	sid, ok := s.sessions.Exchange(token, r.Host, st.remote)
	if !ok {
		if st.remote {
			slog.Warn("login token rejected", "client_ip", ip)
		}
		unauthorized(w, r)
		return
	}
	if st.remote {
		slog.Info("remote session started", "client_ip", ip)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     st.cookieName(r.Host),
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		Secure:   st.secure,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

const unauthorizedPage = `<!doctype html><meta charset="utf-8"><title>vpswatch</title>
<body style="font-family:system-ui;background:#0b0d12;color:#e6e8ef;display:grid;place-items:center;height:100vh;margin:0">
<div><h1 style="font-weight:400">Session expired</h1><p>Run <code>vpswatch open &lt;host&gt;</code> on your laptop, or <code>vpswatch login</code> on the server, to open a new session.</p></div>`

func unauthorized(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(unauthorizedPage))
}
