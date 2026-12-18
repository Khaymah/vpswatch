package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/act"
	"github.com/Khaymah/vpswatch/internal/chat"
	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/live"
	"github.com/Khaymah/vpswatch/internal/model"
)

type fakeExec struct {
	reqs []act.Request
	resp act.Response
	err  error
}

func actionsAgent(t *testing.T, l act.Allowlist, loadErr error, f *fakeExec) *agent {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "act.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	a := &agent{cfg: config.Default(), view: live.New(10, 10), eventCh: make(chan model.Event, 16)}
	a.actions.sock = sock
	a.actions.load = func() (act.Allowlist, error) { return l, loadErr }
	a.actions.call = func(_ string, req act.Request, _ time.Duration) (act.Response, error) {
		f.reqs = append(f.reqs, req)
		if f.resp.Record != nil {
			r := *f.resp.Record
			r.RunID = req.RunID
			f.resp.Record = &r
		}
		return f.resp, f.err
	}
	return a
}

var agentList = act.Allowlist{Actions: []act.Action{{ID: "redis", Verb: act.UnitRestart, Target: "redis-server.service"}}}

func TestActionsList_Reasons(t *testing.T) {
	f := &fakeExec{resp: act.Response{Records: []act.Record{{ID: "redis"}}}}
	a := actionsAgent(t, agentList, nil, f)
	v := a.actionsList()
	if !v.Available || len(v.Items) != 1 || v.Items[0].Hash == "" || len(v.History) != 1 {
		t.Fatalf("view %+v", v)
	}

	a = actionsAgent(t, act.Allowlist{}, act.ErrMissing, f)
	if v := a.actionsList(); v.Available || v.Reason != ReasonNoFile {
		t.Fatalf("missing file: %+v", v)
	}
	a = actionsAgent(t, act.Allowlist{}, errors.New("act: bad action id"), f)
	if v := a.actionsList(); v.Available || v.Reason != ReasonInvalid || v.Error != "bad action id" {
		t.Fatalf("invalid file: %+v", v)
	}
	a = actionsAgent(t, agentList, nil, f)
	a.cfg.Web.Listen = "127.0.0.1:8080"
	if v := a.actionsList(); v.Available || v.Reason != ReasonListener {
		t.Fatalf("listener: %+v", v)
	}
	a = actionsAgent(t, agentList, nil, f)
	a.actions.sock = filepath.Join(t.TempDir(), "missing.sock")
	if v := a.actionsList(); v.Available || v.Reason != ReasonNoExecutor {
		t.Fatalf("no executor: %+v", v)
	}
}

func TestRunAction_NeedsAFreshNonceForTheSameSession(t *testing.T) {
	f := &fakeExec{resp: act.Response{Record: &act.Record{ID: "redis", Target: "redis-server.service", OK: true}}}
	a := actionsAgent(t, agentList, nil, f)
	p, err := a.prepareAction(prepareParams{ID: "redis", Session: "web-aa"})
	if err != nil || len(p.Nonce) != 32 || len(p.Steps) != 1 {
		t.Fatalf("prepare %+v %v", p, err)
	}
	bad := []runParams{
		{ID: "redis", Nonce: "nope", Session: "web-aa"},
		{ID: "redis", Nonce: p.Nonce, Session: "web-bb"},
	}
	for _, rp := range bad {
		if _, err := a.runAction(rp); !errors.Is(err, ipc.ErrInvalid) {
			t.Errorf("%+v: err %v", rp, err)
		}
	}
	if len(f.reqs) != 0 {
		t.Fatal("ran without a valid confirmation")
	}
	p, _ = a.prepareAction(prepareParams{ID: "redis", Session: "web-aa"})
	rec, err := a.runAction(runParams{ID: "redis", Nonce: p.Nonce, Session: "web-aa", Source: "chat"})
	if err != nil || !rec.OK {
		t.Fatalf("run %+v %v", rec, err)
	}
	req := f.reqs[0]
	if req.Op != act.OpRun || req.Hash != agentList.Actions[0].Hash() || req.Source != act.SourceChat || len(req.RunID) != 16 {
		t.Fatalf("req %+v", req)
	}
	if _, err := a.runAction(runParams{ID: "redis", Nonce: p.Nonce, Session: "web-aa"}); err == nil {
		t.Fatal("a nonce ran twice")
	}
	e := <-a.eventCh
	if e.Kind != model.EventActionRun || e.Severity != model.SeverityWarning || !strings.HasPrefix(e.Detail, "run="+req.RunID) {
		t.Fatalf("event %+v", e)
	}
}

func TestRunAction_ExpiredAndOtherID(t *testing.T) {
	f := &fakeExec{}
	l := act.Allowlist{Actions: append(agentList.Actions, act.Action{ID: "nginx", Verb: act.NginxReload})}
	a := actionsAgent(t, l, nil, f)
	p, _ := a.prepareAction(prepareParams{ID: "redis", Session: "s"})
	if _, err := a.runAction(runParams{ID: "nginx", Nonce: p.Nonce, Session: "s"}); err == nil {
		t.Fatal("a nonce for redis ran nginx")
	}
	p, _ = a.prepareAction(prepareParams{ID: "redis", Session: "s"})
	a.actions.mu.Lock()
	pa := a.actions.nonces[p.Nonce]
	pa.expires = time.Now().Add(-time.Second)
	a.actions.nonces[p.Nonce] = pa
	a.actions.mu.Unlock()
	if _, err := a.runAction(runParams{ID: "redis", Nonce: p.Nonce, Session: "s"}); err == nil {
		t.Fatal("an expired nonce ran")
	}
	if _, err := a.prepareAction(prepareParams{ID: "ghost", Session: "s"}); !errors.Is(err, ipc.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	if _, err := a.prepareAction(prepareParams{ID: "redis"}); err == nil {
		t.Fatal("prepared without a session")
	}
	if len(f.reqs) != 0 {
		t.Fatal("executor called")
	}
}

func TestRunAction_HourlyCap(t *testing.T) {
	f := &fakeExec{resp: act.Response{Record: &act.Record{ID: "redis", OK: true}}}
	a := actionsAgent(t, agentList, nil, f)
	for i := 0; i < act.MaxPerHour; i++ {
		p, _ := a.prepareAction(prepareParams{ID: "redis", Session: "s"})
		if _, err := a.runAction(runParams{ID: "redis", Nonce: p.Nonce, Session: "s"}); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		<-a.eventCh
	}
	p, _ := a.prepareAction(prepareParams{ID: "redis", Session: "s"})
	if _, err := a.runAction(runParams{ID: "redis", Nonce: p.Nonce, Session: "s"}); err == nil || !strings.Contains(err.Error(), "an hour") {
		t.Fatalf("over the cap: %v", err)
	}
}

func TestRunAction_RefusalHasNoEvent(t *testing.T) {
	f := &fakeExec{resp: act.Response{V: act.Version, Error: "act: another action is running"}, err: errors.New("act: another action is running")}
	a := actionsAgent(t, agentList, nil, f)
	p, _ := a.prepareAction(prepareParams{ID: "redis", Session: "s"})
	_, err := a.runAction(runParams{ID: "redis", Nonce: p.Nonce, Session: "s"})
	if !errors.Is(err, ipc.ErrInvalid) || !strings.Contains(err.Error(), "another action") {
		t.Fatalf("err %v", err)
	}
	if len(a.eventCh) != 0 {
		t.Fatal("event for a refusal")
	}
}

func TestActionEvent_Failure(t *testing.T) {
	e := actionEvent(act.Record{RunID: "0123456789abcdef", ID: "nginx", OK: false, ExitCode: 1, Error: "act: timed out"}, false)
	if e.Severity != model.SeverityCritical || !strings.Contains(e.Detail, "error=timed out") || e.Text.AR == "" {
		t.Fatalf("event %+v", e)
	}
	if late := actionEvent(act.Record{ID: "x", OK: true}, true); late.Severity != model.SeverityCritical {
		t.Fatalf("late %+v", late)
	}
}

func TestProposeAction_OnlyListedIDs(t *testing.T) {
	a := chatAgent(t)
	a.actions.load = func() (act.Allowlist, error) { return agentList, nil }
	a.actions.sock = filepath.Join(t.TempDir(), "missing.sock")
	tools, _ := a.chatTools(a.conf(), "en")
	var propose, list chat.Tool
	for _, tool := range tools {
		switch tool.Name {
		case "propose_action":
			propose = tool
		case "list_actions":
			list = tool
		}
	}
	if propose.Run == nil || list.Run == nil {
		t.Fatal("action tools not offered")
	}
	out, err := propose.Run(context.Background(), json.RawMessage(`{"id":"redis"}`))
	if err != nil || !strings.Contains(out.(string), "```vpswatch-action\n{\"id\":\"redis\"}\n```") {
		t.Fatalf("propose: %v %v", out, err)
	}
	if _, err := propose.Run(context.Background(), json.RawMessage(`{"id":"rm-rf"}`)); err == nil {
		t.Fatal("proposed an id that is not listed")
	}
	v, err := list.Run(context.Background(), nil)
	if err != nil || len(v.(actionsView).Items) != 1 || v.(actionsView).History != nil {
		t.Fatalf("list: %+v %v", v, err)
	}
}
