package opener

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"sync"
	"time"
)

const (
	openerPath = "/__opener/"
	grantTTL   = 60 * time.Second
)

type CLIStatus struct {
	Version   string    `json:"version"`
	Latest    string    `json:"latest,omitempty"`
	Installed string    `json:"installed,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error,omitempty"`
	Blocked   string    `json:"blocked,omitempty"`
}

type CLI struct {
	Status func() CLIStatus
	Update func(context.Context) (CLIStatus, error)
}

type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

type session struct {
	token string
	proxy *httputil.ReverseProxy
	tr    *http.Transport
	stop  func()
	done  chan struct{}
	err   error
}

func newSession(token string, dial dialFunc, stop func()) *session {
	tr := &http.Transport{DialContext: dial, MaxIdleConnsPerHost: 4, IdleConnTimeout: 90 * time.Second}
	s := &session{token: token, tr: tr, stop: stop, done: make(chan struct{})}
	s.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = "vpswatch"
			pr.Out.Host = pr.In.Host
		},
		Transport:     tr,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "vpswatch: lost the connection to the server", http.StatusBadGateway)
		},
	}
	return s
}

func (s *session) close() {
	s.stop()
	s.tr.CloseIdleConnections()
	<-s.done
}

type front struct {
	ctx     context.Context
	o       Options
	port    int
	origin  string
	secret  string
	start   func(context.Context, Options, int) (*session, error)
	ended   chan *session
	now     func() time.Time
	cookie  string
	mu      sync.Mutex
	cur     *session
	name    string
	busy    bool
	upd     bool
	pending map[string]time.Time
	live    map[*session]bool
	work    sync.WaitGroup
}

func newFront(ctx context.Context, o Options, port int, s *session) *front {
	f := &front{
		ctx:     ctx,
		o:       o,
		port:    port,
		origin:  fmt.Sprintf("http://127.0.0.1:%d", port),
		secret:  rand.Text(),
		start:   startSession,
		ended:   make(chan *session, 1),
		now:     time.Now,
		cookie:  fmt.Sprintf("vpswatch_opener_%d", port),
		cur:     s,
		name:    o.Name,
		pending: map[string]time.Time{},
		live:    map[*session]bool{s: true},
	}
	f.pending[s.token] = f.now().Add(grantTTL)
	go f.watch(s)
	return f
}

func (f *front) watch(s *session) {
	select {
	case <-s.done:
	case <-f.ctx.Done():
		return
	}
	select {
	case f.ended <- s:
	case <-f.ctx.Done():
	}
}

func (f *front) wait() error {
	for {
		select {
		case <-f.ctx.Done():
			f.work.Wait()
			f.mu.Lock()
			live := make([]*session, 0, len(f.live))
			for s := range f.live {
				live = append(live, s)
			}
			f.mu.Unlock()
			for _, s := range live {
				s.close()
			}
			return nil
		case s := <-f.ended:
			f.mu.Lock()
			current := s == f.cur
			f.mu.Unlock()
			if current {
				return s.err
			}
		}
	}
}

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Path) >= len(openerPath) && r.URL.Path[:len(openerPath)] == openerPath {
		f.serveOpener(w, r)
		return
	}
	f.mu.Lock()
	s := f.cur
	grant := false
	if t := r.URL.Query().Get("t"); t != "" {
		if exp, ok := f.pending[t]; ok {
			delete(f.pending, t)
			grant = f.now().Before(exp)
		}
	}
	f.mu.Unlock()
	if grant {
		http.SetCookie(w, &http.Cookie{Name: f.cookie, Value: f.secret, Path: openerPath, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
	s.proxy.ServeHTTP(w, r)
}

type serverView struct {
	Name string `json:"name"`
}

type serversView struct {
	Current string       `json:"current"`
	Servers []serverView `json:"servers"`
}

func (f *front) serveOpener(w http.ResponseWriter, r *http.Request) {
	if len(f.o.Servers) == 0 && f.o.CLI == nil {
		http.NotFound(w, r)
		return
	}
	c, err := r.Cookie(f.cookie)
	if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(f.secret)) != 1 {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	switch r.URL.Path {
	case openerPath + "cli":
		if f.o.CLI == nil {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method"})
			return
		}
		writeJSON(w, http.StatusOK, f.o.CLI.Status())
	case openerPath + "update":
		if f.o.CLI == nil {
			http.NotFound(w, r)
			return
		}
		f.serveUpdate(w, r)
	case openerPath + "servers":
		if len(f.o.Servers) == 0 {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method"})
			return
		}
		f.mu.Lock()
		v := serversView{Current: f.name, Servers: make([]serverView, 0, len(f.o.Servers))}
		f.mu.Unlock()
		for _, s := range f.o.Servers {
			v.Servers = append(v.Servers, serverView{Name: s.Name})
		}
		writeJSON(w, http.StatusOK, v)
	case openerPath + "switch":
		if len(f.o.Servers) == 0 {
			http.NotFound(w, r)
			return
		}
		f.serveSwitch(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (f *front) writeAllowed(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method"})
		return false
	}
	if r.Header.Get("Origin") != f.origin || r.Header.Get("X-Vpswatch-Write") != "1" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return false
	}
	return true
}

func (f *front) serveUpdate(w http.ResponseWriter, r *http.Request) {
	if !f.writeAllowed(w, r) {
		return
	}
	f.mu.Lock()
	if f.upd {
		f.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "update in progress"})
		return
	}
	f.upd = true
	f.work.Add(1)
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.upd = false
		f.mu.Unlock()
		f.work.Done()
	}()
	st, err := f.o.CLI.Update(f.ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "status": st})
		return
	}
	if st.Installed != "" && st.Installed != st.Version {
		_, _ = fmt.Fprintf(f.o.Out, "vpswatch updated to %s (takes effect next launch)\n", st.Installed)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": st})
}

func (f *front) serveSwitch(w http.ResponseWriter, r *http.Request) {
	if !f.writeAllowed(w, r) {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	srv, ok := f.server(in.Name)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown server"})
		return
	}
	f.mu.Lock()
	if f.busy {
		f.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "switch in progress"})
		return
	}
	if srv.Name == f.name {
		f.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"url": "/"})
		return
	}
	f.busy = true
	f.work.Add(1)
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.busy = false
		f.mu.Unlock()
		f.work.Done()
	}()
	o := f.o
	o.Name, o.Target, o.SSHArgs, o.Stdio = srv.Name, srv.Target, srv.SSHArgs, srv.Stdio
	s, err := f.start(f.ctx, o, f.port)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": switchError(err)})
		return
	}
	f.mu.Lock()
	if f.ctx.Err() != nil {
		f.mu.Unlock()
		s.close()
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "closing"})
		return
	}
	old := f.cur
	f.cur, f.name = s, srv.Name
	f.live[s] = true
	for t, exp := range f.pending {
		if !f.now().Before(exp) {
			delete(f.pending, t)
		}
	}
	f.pending[s.token] = f.now().Add(grantTTL)
	f.work.Add(1)
	f.mu.Unlock()
	go f.watch(s)
	go func() {
		defer f.work.Done()
		old.close()
		f.mu.Lock()
		delete(f.live, old)
		f.mu.Unlock()
	}()
	_, _ = fmt.Fprintf(f.o.Out, "switched to %s\n", srv.Name)
	writeJSON(w, http.StatusOK, map[string]string{"url": "/?t=" + s.token})
}

func (f *front) server(name string) (Server, bool) {
	for _, s := range f.o.Servers {
		if s.Name == name {
			return s, true
		}
	}
	return Server{}, false
}

func switchError(err error) string {
	switch {
	case errors.Is(err, ErrNoToken):
		return "the server did not answer over ssh"
	case errors.Is(err, ErrForwardFailed):
		return "the dashboard on the server is not reachable"
	default:
		return "could not connect to the server"
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
