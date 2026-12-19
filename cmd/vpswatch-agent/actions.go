package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/act"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	nonceTTL       = 60 * time.Second
	maxNonces      = 20
	actionCallWait = 100 * time.Second
	reconcileSpan  = 24 * time.Hour

	ReasonNoFile     = "no_file"
	ReasonInvalid    = "invalid"
	ReasonListener   = "listener"
	ReasonNoExecutor = "no_executor"
)

type actionsState struct {
	sock    string
	load    func() (act.Allowlist, error)
	call    func(string, act.Request, time.Duration) (act.Response, error)
	run     sync.Mutex
	mu      sync.Mutex
	nonces  map[string]pendingAction
	history []time.Time
}

type pendingAction struct {
	id, hash, session string
	expires           time.Time
}

type actionItem struct {
	ID     string     `json:"id"`
	Verb   act.Verb   `json:"verb"`
	Target string     `json:"target,omitempty"`
	User   string     `json:"user,omitempty"`
	Steps  [][]string `json:"steps"`
	Hash   string     `json:"hash"`
}

type actionsView struct {
	Available bool         `json:"available"`
	Reason    string       `json:"reason,omitempty"`
	Error     string       `json:"error,omitempty"`
	Items     []actionItem `json:"items"`
	History   []act.Record `json:"history"`
}

type prepareParams struct {
	ID      string `json:"id"`
	Session string `json:"session"`
}

type prepared struct {
	Nonce     string     `json:"nonce"`
	ID        string     `json:"id"`
	Steps     [][]string `json:"steps"`
	ExpiresAt time.Time  `json:"expires_at"`
}

type runParams struct {
	ID      string `json:"id"`
	Nonce   string `json:"nonce"`
	Session string `json:"session"`
	Source  string `json:"source"`
}

func (s *actionsState) socket() string {
	if s.sock == "" {
		return act.DefaultSock
	}
	return s.sock
}

func (s *actionsState) allowlist() (act.Allowlist, error) {
	if s.load == nil {
		return act.Load(act.DefaultPath)
	}
	return s.load()
}

func (s *actionsState) exec(req act.Request, wait time.Duration) (act.Response, error) {
	if s.call == nil {
		return act.Call(s.socket(), req, wait)
	}
	return s.call(s.socket(), req, wait)
}

func (a *agent) actionsAvailable() (act.Allowlist, string, error) {
	l, err := a.actions.allowlist()
	switch {
	case errors.Is(err, act.ErrMissing):
		return l, ReasonNoFile, nil
	case err != nil:
		return l, ReasonInvalid, err
	case a.cfg.Web.Remote() && !l.AllowWithListener:
		return l, ReasonListener, nil
	}
	if fi, err := os.Stat(a.actions.socket()); err != nil || fi.Mode()&os.ModeSocket == 0 {
		return l, ReasonNoExecutor, nil
	}
	return l, "", nil
}

func (a *agent) actionsHandlers(h map[string]ipc.Handler) {
	h[ipc.MethodActionsList] = func(context.Context, json.RawMessage) (any, error) {
		return a.actionsList(), nil
	}
	h[ipc.MethodActionPrepare] = func(_ context.Context, raw json.RawMessage) (any, error) {
		var p prepareParams
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.prepareAction(p)
	}
	h[ipc.MethodActionRun] = func(_ context.Context, raw json.RawMessage) (any, error) {
		var p runParams
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.runAction(p)
	}
}

func (a *agent) actionsList() actionsView {
	l, reason, err := a.actionsAvailable()
	v := actionsView{Available: reason == "", Reason: reason, Items: []actionItem{}, History: []act.Record{}}
	if err != nil {
		v.Error = strings.TrimPrefix(err.Error(), "act: ")
	}
	for _, x := range l.Actions {
		v.Items = append(v.Items, actionItem{ID: x.ID, Verb: x.Verb, Target: x.Target, User: x.User, Steps: x.Steps(), Hash: x.Hash()})
	}
	if reason == "" || reason == ReasonListener {
		if resp, err := a.actions.exec(act.Request{Op: act.OpLog}, 10*time.Second); err == nil && resp.Records != nil {
			v.History = resp.Records
		}
	}
	return v
}

func (a *agent) prepareAction(p prepareParams) (prepared, error) {
	l, reason, err := a.actionsAvailable()
	if err != nil {
		return prepared{}, ipc.Invalid(err)
	}
	if reason != "" {
		return prepared{}, ipc.Invalid(fmt.Errorf("actions are not available (%s)", reason))
	}
	x, ok := l.Find(p.ID)
	if !ok {
		return prepared{}, ipc.ErrNotFound
	}
	if p.Session == "" {
		return prepared{}, ipc.Invalid(errors.New("a session is required"))
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return prepared{}, err
	}
	nonce := hex.EncodeToString(b)
	now := time.Now()
	s := &a.actions
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nonces == nil {
		s.nonces = map[string]pendingAction{}
	}
	for k, v := range s.nonces {
		if now.After(v.expires) {
			delete(s.nonces, k)
		}
	}
	if len(s.nonces) >= maxNonces {
		return prepared{}, ipc.Invalid(errors.New("too many pending confirmations, wait a minute"))
	}
	s.nonces[nonce] = pendingAction{id: x.ID, hash: x.Hash(), session: p.Session, expires: now.Add(nonceTTL)}
	return prepared{Nonce: nonce, ID: x.ID, Steps: x.Steps(), ExpiresAt: now.Add(nonceTTL)}, nil
}

func (a *agent) takeNonce(p runParams, now time.Time) (pendingAction, error) {
	s := &a.actions
	s.mu.Lock()
	defer s.mu.Unlock()
	pa, ok := s.nonces[p.Nonce]
	delete(s.nonces, p.Nonce)
	if !ok || now.After(pa.expires) || pa.id != p.ID || pa.session == "" || pa.session != p.Session {
		return pendingAction{}, ipc.Invalid(errors.New("this confirmation expired; press the button again"))
	}
	return pa, nil
}

func (a *agent) spendSlot(now time.Time) error {
	s := &a.actions
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.history[:0]
	for _, t := range s.history {
		if now.Sub(t) < time.Hour {
			kept = append(kept, t)
		}
	}
	s.history = kept
	if len(s.history) >= act.MaxPerHour {
		return ipc.Invalid(fmt.Errorf("at most %d actions an hour", act.MaxPerHour))
	}
	s.history = append(s.history, now)
	return nil
}

func (a *agent) runAction(p runParams) (act.Record, error) {
	now := time.Now()
	pa, err := a.takeNonce(p, now)
	if err != nil {
		return act.Record{}, err
	}
	if !a.actions.run.TryLock() {
		return act.Record{}, ipc.Invalid(errors.New("another action is running"))
	}
	defer a.actions.run.Unlock()
	_, reason, err := a.actionsAvailable()
	if err != nil {
		return act.Record{}, ipc.Invalid(err)
	}
	if reason != "" {
		return act.Record{}, ipc.Invalid(fmt.Errorf("actions are not available (%s)", reason))
	}
	if err := a.spendSlot(now); err != nil {
		return act.Record{}, err
	}
	source := act.SourceDashboard
	if p.Source == act.SourceChat {
		source = act.SourceChat
	}
	resp, err := a.actions.exec(act.Request{Op: act.OpRun, ID: pa.id, Hash: pa.hash, Source: source}, actionCallWait)
	if resp.Record == nil {
		if err == nil {
			err = errors.New("act: the executor returned no result")
		}
		slog.Warn("action refused", "id", pa.id, "err", err)
		return act.Record{}, ipc.Invalid(errors.New(strings.TrimPrefix(err.Error(), "act: ")))
	}
	a.emit(actionEvent(*resp.Record, false))
	return *resp.Record, nil
}

func actionEvent(r act.Record, late bool) model.Event {
	name := r.ID
	if r.Target != "" {
		name += " (" + r.Target + ")"
	}
	e := model.Event{At: r.Start, Kind: model.EventActionRun, Severity: model.SeverityWarning, Path: r.ID,
		Detail: fmt.Sprintf("run=%s source=%s ok=%t exit=%d", r.RunID, r.Source, r.OK, r.ExitCode)}
	if r.OK {
		e.Text = model.Text{AR: "نُفّذ الإجراء " + name + " بنجاح", EN: "Action " + name + " ran successfully"}
	} else {
		e.Severity = model.SeverityCritical
		e.Text = model.Text{AR: "فشل الإجراء " + name, EN: "Action " + name + " failed"}
		if r.Error != "" {
			e.Detail += " error=" + strings.TrimPrefix(r.Error, "act: ")
		}
	}
	if late {
		e.Severity = model.SeverityCritical
		e.Text = model.Text{AR: "نُفّذ الإجراء " + name + " ولم يظهر في سجل vpswatch وقتها", EN: "Action " + name + " ran without being recorded by vpswatch at the time"}
	}
	return e
}

func (a *agent) reconcileActions(ctx context.Context) {
	if a.store == nil {
		return
	}
	if _, err := os.Stat(a.actions.socket()); err != nil {
		return
	}
	resp, err := a.actions.exec(act.Request{Op: act.OpLog}, 10*time.Second)
	if err != nil || len(resp.Records) == 0 {
		return
	}
	since := time.Now().Add(-reconcileSpan)
	events, err := a.store.EventsOfKind(ctx, model.EventActionRun, since.Add(-time.Minute), 5000)
	if err != nil {
		slog.Warn("reconcile actions", "err", err)
		return
	}
	seen := map[string]bool{}
	for _, e := range events {
		if e.Kind != model.EventActionRun {
			continue
		}
		if id, ok := strings.CutPrefix(e.Detail, "run="); ok {
			id, _, _ = strings.Cut(id, " ")
			seen[id] = true
		}
	}
	for _, r := range resp.Records {
		if r.Start.Before(since) || seen[r.RunID] {
			continue
		}
		a.emit(actionEvent(r, true))
	}
}
