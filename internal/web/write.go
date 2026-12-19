package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/ipc"
)

const (
	writesPerMinute = 30
	maxWriteBody    = 64 << 10
	freshFor        = 15 * time.Minute
	writeHeader     = "X-Vpswatch-Write"
	ReauthRequired  = "reauth_required"
	testWithin      = 20 * time.Second
	explainWithin   = 100 * time.Second
	chatWithin      = 200 * time.Second
)

var writePaths = map[string]bool{
	"/api/settings":         true,
	"/api/settings/reset":   true,
	"/api/settings/test":    true,
	"/api/insights/ignore":  true,
	"/api/insights/explain": true,
	"/api/chat/send":        true,
	"/api/chat/delete":      true,
	"/api/actions/prepare":  true,
	"/api/actions/run":      true,
}

type actorKey struct{}

func (s *Server) allowWrite(st site, r *http.Request, sid string) (actor string, code int, msg string) {
	info, ok := s.sessions.Info(sid)
	switch {
	case !ok:
		return "", http.StatusUnauthorized, "unauthorized"
	case r.Header.Get(writeHeader) != "1":
		return "", http.StatusForbidden, "missing write header"
	case !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json"):
		return "", http.StatusUnsupportedMediaType, "content type must be application/json"
	}
	scheme := "http://"
	if st.secure {
		scheme = "https://"
	}
	if origin := r.Header.Get("Origin"); origin != "" && !strings.EqualFold(origin, scheme+r.Host) {
		return "", http.StatusForbidden, "cross-origin write refused"
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return "", http.StatusForbidden, "cross-origin write refused"
	}
	if st.remote && s.now().Sub(info.CreatedAt) > freshFor {
		return "", http.StatusForbidden, ReauthRequired
	}
	if !s.writes.allow(info.ID, s.now()) {
		return "", http.StatusTooManyRequests, "too many changes, wait a minute"
	}
	return "web-" + info.ID, 0, ""
}

func actorOf(r *http.Request) string {
	a, _ := r.Context().Value(actorKey{}).(string)
	return a
}

func (s *Server) writeResult(w http.ResponseWriter, err error, out json.RawMessage) {
	switch {
	case err == nil:
		writeJSON(w, out)
	case errors.Is(err, ipc.ErrConflict):
		writeError(w, http.StatusConflict, "settings_changed")
	case errors.Is(err, ipc.ErrInvalid):
		msg := err.Error()
		for _, p := range []string{"config: ", "settings: ", "alert: "} {
			msg = strings.TrimPrefix(msg, p)
		}
		writeError(w, http.StatusBadRequest, msg)
	default:
		s.agentError(w, err)
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "bad request body")
		return false
	}
	return true
}

func (s *Server) handleSettingsSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Settings json.RawMessage `json:"settings"`
		Revision string          `json:"revision"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if len(body.Settings) == 0 {
		writeError(w, http.StatusBadRequest, "settings are required")
		return
	}
	var out json.RawMessage
	err := s.agent.Call(r.Context(), ipc.MethodSettingsSet, map[string]any{"settings": body.Settings, "revision": body.Revision, "actor": actorOf(r)}, &out)
	s.writeResult(w, err, out)
}

func (s *Server) handleSettingsReset(w http.ResponseWriter, r *http.Request) {
	var out json.RawMessage
	err := s.agent.Call(r.Context(), ipc.MethodSettingsReset, map[string]any{"actor": actorOf(r)}, &out)
	s.writeResult(w, err, out)
}

func (s *Server) handleChannelTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	var out json.RawMessage
	err := s.agent.Call(ipc.WithTimeout(r.Context(), testWithin), ipc.MethodChannelTest, map[string]any{"id": body.ID}, &out)
	s.writeResult(w, err, out)
}

func (s *Server) handleExplain(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID   string `json:"id"`
		Lang string `json:"lang"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(explainWithin + 10*time.Second))
	var out json.RawMessage
	err := s.agent.Call(ipc.WithTimeout(r.Context(), explainWithin), ipc.MethodInsightExplain, map[string]any{"id": body.ID, "lang": body.Lang}, &out)
	s.writeResult(w, err, out)
}

func (s *Server) handleIgnore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID     string `json:"id"`
		Days   int    `json:"days"`
		Note   string `json:"note"`
		Remove bool   `json:"remove"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	var out json.RawMessage
	err := s.agent.Call(r.Context(), ipc.MethodInsightIgnore, map[string]any{"id": body.ID, "days": body.Days, "note": body.Note, "remove": body.Remove, "actor": actorOf(r)}, &out)
	s.writeResult(w, err, out)
}

func (s *Server) handleChatSend(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ConversationID int64  `json:"conversation_id"`
		Text           string `json:"text"`
		Page           string `json:"page"`
		Lang           string `json:"lang"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.ConversationID < 0 {
		writeError(w, http.StatusBadRequest, "bad conversation id")
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(chatWithin + 10*time.Second))
	started := false
	line := func(v any) {
		if !started {
			h := w.Header()
			h.Set("Content-Type", "application/x-ndjson")
			h.Set("Cache-Control", "no-store")
			h.Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
			started = true
		}
		_ = json.NewEncoder(w).Encode(v)
		_ = rc.Flush()
	}
	ctx := ipc.WithEvents(ipc.WithTimeout(r.Context(), chatWithin), func(raw json.RawMessage) {
		line(map[string]json.RawMessage{"event": raw})
	})
	var out json.RawMessage
	err := s.agent.Call(ctx, ipc.MethodChatSend, body, &out)
	switch {
	case !started:
		s.writeResult(w, err, out)
	case err == nil:
		line(map[string]json.RawMessage{"result": out})
	case errors.Is(err, ipc.ErrInvalid):
		line(map[string]any{"error": map[string]string{"kind": "invalid", "message": err.Error()}})
	case errors.Is(err, ipc.ErrNotFound):
		line(map[string]any{"error": map[string]string{"kind": "invalid", "message": "not found"}})
	default:
		line(map[string]any{"error": map[string]string{"kind": "down"}})
	}
}

func (s *Server) handleChatDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID  int64 `json:"id"`
		All bool  `json:"all"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	var out json.RawMessage
	err := s.agent.Call(r.Context(), ipc.MethodChatDelete, body, &out)
	s.writeResult(w, err, out)
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "bad id")
		return
	}
	var out json.RawMessage
	if err := s.agent.Call(r.Context(), ipc.MethodChatGet, map[string]int64{"id": id}, &out); err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, out)
}
