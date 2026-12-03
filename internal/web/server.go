package web

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

var allowedHost = regexp.MustCompile(`^127\.0\.0\.1:[0-9]{1,5}$`)

type Agent interface {
	Call(ctx context.Context, method string, params, out any) error
}

type Server struct {
	agent    Agent
	sessions *Sessions
	mux      *http.ServeMux
}

func New(agent Agent, sessions *Sessions) *Server {
	s := &Server{agent: agent, sessions: sessions, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.secure(s.mux) }

func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	hs := &http.Server{
		Handler:           s.Handler(),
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
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("web: serve: %w", err)
	}
	return nil
}

func cookieName(host string) string {
	_, port, _ := strings.Cut(host, ":")
	return "vpswatch_" + port
}

func (s *Server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if !allowedHost.MatchString(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "read-only", http.StatusMethodNotAllowed)
			return
		}
		if token := r.URL.Query().Get("t"); token != "" && r.URL.Path == "/" {
			s.exchange(w, r, token)
			return
		}
		c, err := r.Cookie(cookieName(r.Host))
		if err != nil || !s.sessions.Valid(c.Value, r.Host) {
			unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) exchange(w http.ResponseWriter, r *http.Request, token string) {
	sid, ok := s.sessions.Exchange(token, r.Host)
	if !ok {
		unauthorized(w, r)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName(r.Host),
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

const unauthorizedPage = `<!doctype html><meta charset="utf-8"><title>vpswatch</title>
<body style="font-family:system-ui;background:#0b0d12;color:#e6e8ef;display:grid;place-items:center;height:100vh;margin:0">
<div><h1 style="font-weight:400">Session expired</h1><p>Run <code>vpswatch open &lt;host&gt;</code> on your laptop to open a new session.</p></div>`

func unauthorized(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(unauthorizedPage))
}
