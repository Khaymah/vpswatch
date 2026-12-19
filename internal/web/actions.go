package web

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Khaymah/vpswatch/internal/ipc"
)

const (
	actionWithin = 110 * time.Second
	SSHOnly      = "actions_ssh_only"
)

type remoteKey struct{}

func isRemote(r *http.Request) bool {
	remote, ok := r.Context().Value(remoteKey{}).(bool)
	return !ok || remote
}

func (s *Server) handleActions(w http.ResponseWriter, r *http.Request) {
	var out map[string]json.RawMessage
	if err := s.agent.Call(r.Context(), ipc.MethodActionsList, nil, &out); err != nil {
		s.agentError(w, err)
		return
	}
	if out == nil {
		out = map[string]json.RawMessage{}
	}
	remote := isRemote(r)
	if remote {
		var hist []map[string]json.RawMessage
		if json.Unmarshal(out["history"], &hist) == nil {
			for _, h := range hist {
				delete(h, "output")
				delete(h, "error")
			}
			out["history"], _ = json.Marshal(hist)
		}
	}
	out["ssh"], _ = json.Marshal(!remote)
	writeJSON(w, out)
}

func (s *Server) handleActionPrepare(w http.ResponseWriter, r *http.Request) {
	if isRemote(r) {
		writeError(w, http.StatusForbidden, SSHOnly)
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	var out json.RawMessage
	err := s.agent.Call(r.Context(), ipc.MethodActionPrepare, map[string]string{"id": body.ID, "session": actorOf(r)}, &out)
	s.writeResult(w, err, out)
}

func (s *Server) handleActionRun(w http.ResponseWriter, r *http.Request) {
	if isRemote(r) {
		writeError(w, http.StatusForbidden, SSHOnly)
		return
	}
	var body struct {
		ID     string `json:"id"`
		Nonce  string `json:"nonce"`
		Source string `json:"source"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(actionWithin + 10*time.Second))
	ctx := context.WithoutCancel(r.Context())
	var out json.RawMessage
	err := s.agent.Call(ipc.WithTimeout(ctx, actionWithin), ipc.MethodActionRun,
		map[string]string{"id": body.ID, "nonce": body.Nonce, "session": actorOf(r), "source": body.Source}, &out)
	s.writeResult(w, err, out)
}
