//go:build linux

package act

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Khaymah/vpswatch/internal/applog"
	"github.com/Khaymah/vpswatch/internal/config"
)

const maxAuditBytes = 1 << 20

type Step struct {
	Argv []string
	As   *Account
}

type Account struct {
	UID, GID uint32
	Groups   []uint32
	Home     string
	Name     string
}

type Executor struct {
	Allowlist func() (Allowlist, error)
	Config    string
	StateDir  string
	AgentUID  uint32
	Now       func() time.Time
	Check     func(context.Context, Action) (*Account, error)
	Run       func(context.Context, Step) (int, []byte, error)
	Log       io.Writer
	Timeout   time.Duration
}

func (e *Executor) Serve(ctx context.Context, conn *net.UnixConn) error {
	defer func() { _ = conn.Close() }()
	uid, err := peerUID(conn)
	if err != nil {
		return err
	}
	if uid != e.AgentUID {
		return fmt.Errorf("act: refusing a connection from uid %d", uid)
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	var req Request
	if err := json.NewDecoder(io.LimitReader(conn, 4<<10)).Decode(&req); err != nil {
		return fmt.Errorf("act: bad request: %w", err)
	}
	_ = conn.SetReadDeadline(time.Time{})
	resp := e.Handle(ctx, req)
	return json.NewEncoder(conn).Encode(resp)
}

func peerUID(conn *net.UnixConn) (uint32, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *syscall.Ucred
	var cerr error
	if err := raw.Control(func(fd uintptr) {
		cred, cerr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if cerr != nil {
		return 0, fmt.Errorf("act: peer credentials: %w", cerr)
	}
	return cred.Uid, nil
}

func (e *Executor) Handle(ctx context.Context, req Request) Response {
	resp := Response{V: Version}
	if req.V != Version {
		resp.Error = fmt.Sprintf("act: the agent speaks version %d, the executor %d; update vpswatch", req.V, Version)
		return resp
	}
	switch req.Op {
	case OpLog:
		recs, err := e.records()
		if err != nil {
			resp.Error = err.Error()
		}
		resp.Records = recs
	case OpRun:
		rec, err := e.run(ctx, req)
		if err != nil {
			resp.Error = err.Error()
			if e.Log != nil {
				_, _ = fmt.Fprintf(e.Log, "vpswatch act: refused id=%q: %v\n", req.ID, err)
			}
		}
		resp.Record = rec
	default:
		resp.Error = "act: unknown op"
	}
	return resp
}

func (e *Executor) run(ctx context.Context, req Request) (*Record, error) {
	if err := os.MkdirAll(e.StateDir, 0o700); err != nil {
		return nil, fmt.Errorf("act: state dir: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(e.StateDir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("act: lock: %w", err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.New("act: another action is running")
	}
	l, err := e.Allowlist()
	if err != nil {
		return nil, err
	}
	a, ok := l.Find(req.ID)
	if !ok {
		return nil, fmt.Errorf("act: %q is not in the allowlist", req.ID)
	}
	if req.Hash != a.Hash() {
		return nil, errors.New("act: the action changed since it was shown; reload the page")
	}
	cfg, err := config.Load(e.Config)
	if err != nil {
		return nil, fmt.Errorf("act: config: %w", err)
	}
	if cfg.Web.Remote() && !l.AllowWithListener {
		return nil, errors.New("act: actions are off while web.listen is set (allow_with_listener in the allowlist turns them on)")
	}
	now := e.Now()
	rec := &Record{RunID: newRunID(), ID: a.ID, Verb: a.Verb, Target: a.Target, Source: req.Source, Start: now, ExitCode: -1}
	if rec.Source != SourceChat {
		rec.Source = SourceDashboard
	}
	acct, err := e.Check(ctx, a)
	if err == nil {
		err = e.reserve(a.ID, now)
		if err != nil {
			return nil, err
		}
		started := *rec
		started.Error = "act: started; no result was recorded"
		e.audit(started)
		rec.ExitCode, rec.Output, err = e.steps(ctx, a, acct)
	}
	rec.DurationMs = e.Now().Sub(now).Milliseconds()
	rec.OK = err == nil && rec.ExitCode == 0
	if err != nil {
		rec.Error = err.Error()
	}
	e.audit(*rec)
	return rec, nil
}

func (e *Executor) steps(ctx context.Context, a Action, acct *Account) (int, string, error) {
	var out strings.Builder
	timeout := e.Timeout
	if timeout == 0 {
		timeout = RunTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for _, argv := range a.Steps() {
		st := Step{Argv: argv}
		if a.Verb == PM2Restart {
			st.As = acct
		}
		code, b, err := e.Run(cctx, st)
		timedOut := errors.Is(cctx.Err(), context.DeadlineExceeded)
		out.Write(b)
		if timedOut {
			return -1, cleanOutput(out.String()), errors.New("act: timed out")
		}
		if err != nil {
			return -1, cleanOutput(out.String()), err
		}
		if code != 0 {
			return code, cleanOutput(out.String()), nil
		}
	}
	return 0, cleanOutput(out.String()), nil
}

func cleanOutput(s string) string {
	if len(s) > 4*MaxOutput {
		s = s[len(s)-4*MaxOutput:]
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if strings.ContainsAny(l, "│┌└├┬┴┼─") {
			continue
		}
		if l = applog.Redact(l); l != "" {
			lines = append(lines, l)
		}
	}
	s = strings.Join(lines, "\n")
	if len(s) > MaxOutput {
		s = s[len(s)-MaxOutput:]
	}
	return strings.ToValidUTF8(s, "")
}

type runsFile struct {
	Runs []struct {
		ID string    `json:"id"`
		At time.Time `json:"at"`
	} `json:"runs"`
}

func (e *Executor) reserve(id string, now time.Time) error {
	path := filepath.Join(e.StateDir, "runs.json")
	var rf runsFile
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &rf); err != nil {
			return fmt.Errorf("act: %s is damaged; remove it as root to reset the limit", path)
		}
	case !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("act: rate state: %w", err)
	}
	kept := rf.Runs[:0]
	for _, r := range rf.Runs {
		if now.Sub(r.At) < time.Hour {
			kept = append(kept, r)
		}
	}
	rf.Runs = kept
	if len(rf.Runs) >= MaxPerHour {
		return fmt.Errorf("act: at most %d actions an hour", MaxPerHour)
	}
	for _, r := range rf.Runs {
		if r.ID == id && now.Sub(r.At) < MinGap {
			return fmt.Errorf("act: %q ran less than %s ago", id, MinGap)
		}
	}
	rf.Runs = append(rf.Runs, struct {
		ID string    `json:"id"`
		At time.Time `json:"at"`
	}{id, now})
	b, _ = json.Marshal(rf)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("act: rate state: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("act: rate state: %w", err)
	}
	return nil
}

func (e *Executor) audit(rec Record) {
	path := filepath.Join(e.StateDir, "audit.log")
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxAuditBytes {
		_ = os.Rename(path, path+".1")
	}
	b, _ := json.Marshal(rec)
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.Write(append(b, '\n'))
		_ = f.Close()
	}
	if e.Log != nil {
		_, _ = fmt.Fprintf(e.Log, "vpswatch act: run=%s id=%s verb=%s target=%q source=%s ok=%t exit=%d error=%q\n",
			rec.RunID, rec.ID, rec.Verb, rec.Target, rec.Source, rec.OK, rec.ExitCode, rec.Error)
	}
}

func (e *Executor) records() ([]Record, error) {
	var out []Record
	for _, name := range []string{"audit.log.1", "audit.log"} {
		f, err := os.Open(filepath.Join(e.StateDir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("act: audit log: %w", err)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64<<10), 64<<10)
		for sc.Scan() {
			var r Record
			if json.Unmarshal(sc.Bytes(), &r) != nil {
				continue
			}
			if n := len(out); n > 0 && out[n-1].RunID == r.RunID {
				out[n-1] = r
				continue
			}
			out = append(out, r)
		}
		err = sc.Err()
		_ = f.Close()
		if err != nil {
			return out, fmt.Errorf("act: audit log: %w", err)
		}
	}
	if len(out) > LogEntries {
		out = out[len(out)-LogEntries:]
	}
	return out, nil
}

func newRunID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
