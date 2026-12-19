package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

const topProcs = 40

type liveView struct {
	At           time.Time            `json:"at"`
	Interval     time.Duration        `json:"interval_ns"`
	Host         model.Host           `json:"host"`
	Groups       []model.Group        `json:"groups"`
	Procs        []model.Proc         `json:"procs"`
	ProcCount    int                  `json:"proc_count"`
	OpenIncident *model.Incident      `json:"open_incident,omitempty"`
	Status       []model.SignalStatus `json:"status"`
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/live", s.handleLive)
	s.mux.HandleFunc("GET /api/history", s.handleHistory)
	s.mux.HandleFunc("GET /api/incidents", s.proxy(ipc.MethodIncidentsList))
	s.mux.HandleFunc("GET /api/incidents/{id}", s.handleIncident)
	s.mux.HandleFunc("GET /api/memory", s.proxy(ipc.MethodMemoryGet))
	s.mux.HandleFunc("GET /api/status", s.proxy(ipc.MethodAgentStatus))
	s.mux.HandleFunc("GET /api/services", s.proxy(ipc.MethodServicesList))
	s.mux.HandleFunc("GET /api/findings", s.proxy(ipc.MethodFindingsList))
	s.mux.HandleFunc("GET /api/inventory", s.proxy(ipc.MethodInventoryGet))
	s.mux.HandleFunc("GET /api/overview", s.proxy(ipc.MethodOverviewGet))
	s.mux.HandleFunc("GET /api/apps", s.proxy(ipc.MethodAppsList))
	s.mux.HandleFunc("GET /api/app", s.handleApp(ipc.MethodAppGet))
	s.mux.HandleFunc("GET /api/app/analysis", s.handleApp(ipc.MethodAppAnalysis))
	s.mux.HandleFunc("GET /api/service/errors", s.handleApp(ipc.MethodServiceErrors))
	s.mux.HandleFunc("GET /api/files", s.proxy(ipc.MethodFilesAudit))
	s.mux.HandleFunc("GET /api/events", s.handleEvents)
	s.mux.HandleFunc("GET /api/config", s.proxy(ipc.MethodConfigGet))
	s.mux.HandleFunc("GET /api/settings", s.proxy(ipc.MethodSettingsGet))
	s.mux.HandleFunc("GET /api/posture", s.proxy(ipc.MethodPostureGet))
	s.mux.HandleFunc("GET /api/report", s.handleReport(false))
	s.mux.HandleFunc("GET /api/report.csv", s.handleReport(true))
	s.mux.HandleFunc("POST /api/settings", s.handleSettingsSet)
	s.mux.HandleFunc("POST /api/settings/reset", s.handleSettingsReset)
	s.mux.HandleFunc("POST /api/settings/test", s.handleChannelTest)
	s.mux.HandleFunc("POST /api/insights/ignore", s.handleIgnore)
	s.mux.HandleFunc("POST /api/insights/explain", s.handleExplain)
	s.mux.HandleFunc("GET /api/chats", s.proxy(ipc.MethodChatList))
	s.mux.HandleFunc("GET /api/chats/{id}", s.handleChat)
	s.mux.HandleFunc("POST /api/chat/send", s.handleChatSend)
	s.mux.HandleFunc("POST /api/chat/delete", s.handleChatDelete)
	s.mux.HandleFunc("GET /api/actions", s.handleActions)
	s.mux.HandleFunc("POST /api/actions/prepare", s.handleActionPrepare)
	s.mux.HandleFunc("POST /api/actions/run", s.handleActionRun)
	s.mux.HandleFunc("GET /api/history/range", s.handleRange(ipc.MethodHistoryRange))
	s.mux.HandleFunc("GET /api/groups/{key}/history", s.handleRange(ipc.MethodGroupHistory))
	s.mux.HandleFunc("GET /api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	s.mux.Handle("GET /", spaHandler())
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write json", "err", err)
	}
}

func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *Server) agentError(w http.ResponseWriter, err error) {
	if errors.Is(err, ipc.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	slog.Warn("agent call failed", "err", err)
	writeError(w, http.StatusBadGateway, "agent unavailable")
}

func (s *Server) proxy(method string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var out json.RawMessage
		if err := s.agent.Call(r.Context(), method, nil, &out); err != nil {
			s.agentError(w, err)
			return
		}
		writeJSON(w, out)
	}
}

func (s *Server) handleIncident(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "bad id")
		return
	}
	var out json.RawMessage
	if err := s.agent.Call(r.Context(), ipc.MethodIncidentGet, map[string]int64{"id": id}, &out); err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, out)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	minutes := 60
	if v := r.URL.Query().Get("minutes"); v != "" {
		m, err := strconv.Atoi(v)
		if err != nil || m < 1 || m > 7*24*60 {
			writeError(w, http.StatusBadRequest, "bad minutes")
			return
		}
		minutes = m
	}
	since := time.Now().Add(-time.Duration(minutes) * time.Minute)
	var out json.RawMessage
	if err := s.agent.Call(r.Context(), ipc.MethodHistoryGet, map[string]time.Time{"since": since}, &out); err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, out)
}

func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	var snap model.Snapshot
	if err := s.agent.Call(r.Context(), ipc.MethodSnapshotGet, nil, &snap); err != nil {
		s.agentError(w, err)
		return
	}
	var incidents []model.Incident
	if err := s.agent.Call(r.Context(), ipc.MethodIncidentsList, nil, &incidents); err != nil {
		s.agentError(w, err)
		return
	}
	v := liveView{At: snap.At, Interval: snap.Interval, Host: snap.Host, Groups: snap.Groups, ProcCount: len(snap.Procs), Procs: TopProcs(snap.Procs, topProcs), Status: snap.Status}
	if len(incidents) > 0 && incidents[0].IsOpen() {
		v.OpenIncident = &incidents[0]
	}
	writeJSON(w, v)
}

func TopProcs(procs []model.Proc, n int) []model.Proc {
	pick := map[model.ProcKey]struct{}{}
	byCPU := append([]model.Proc(nil), procs...)
	sort.SliceStable(byCPU, func(i, j int) bool { return byCPU[i].CPUPct > byCPU[j].CPUPct })
	byRSS := append([]model.Proc(nil), procs...)
	sort.SliceStable(byRSS, func(i, j int) bool { return byRSS[i].RSSBytes > byRSS[j].RSSBytes })
	out := make([]model.Proc, 0, 2*n)
	add := func(list []model.Proc) {
		for i := 0; i < len(list) && i < n; i++ {
			if _, dup := pick[list[i].Key]; dup {
				continue
			}
			pick[list[i].Key] = struct{}{}
			out = append(out, list[i])
		}
	}
	add(byCPU)
	add(byRSS)
	return out
}

func ParseRange(v string) (time.Duration, bool) {
	if v == "" {
		return time.Hour, true
	}
	if days, ok := strings.CutSuffix(v, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil {
			return 0, false
		}
		v = strconv.Itoa(n*24) + "h"
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Minute || d > 90*24*time.Hour {
		return 0, false
	}
	return d, true
}

func (s *Server) handleRange(method string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		span, ok := ParseRange(r.URL.Query().Get("range"))
		if !ok {
			writeError(w, http.StatusBadRequest, "bad range")
			return
		}
		to := time.Now()
		params := map[string]any{"from": to.Add(-span), "to": to}
		if key := r.PathValue("key"); key != "" {
			params["group_key"] = key
		}
		var out json.RawMessage
		if err := s.agent.Call(r.Context(), method, params, &out); err != nil {
			s.agentError(w, err)
			return
		}
		writeJSON(w, out)
	}
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	span := 7 * 24 * time.Hour
	if v := q.Get("range"); v != "" {
		d, ok := ParseRange(v)
		if !ok {
			writeError(w, http.StatusBadRequest, "bad range")
			return
		}
		span = d
	}
	limit := 200
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			writeError(w, http.StatusBadRequest, "bad limit")
			return
		}
		limit = n
	}
	var out json.RawMessage
	if err := s.agent.Call(r.Context(), ipc.MethodEventsList, map[string]any{"since": time.Now().Add(-span), "limit": limit}, &out); err != nil {
		s.agentError(w, err)
		return
	}
	writeJSON(w, out)
}

func (s *Server) handleReport(csv bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		days := 30
		if v := r.URL.Query().Get("days"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 90 {
				writeError(w, http.StatusBadRequest, "days must be between 1 and 90")
				return
			}
			days = n
		}
		if !csv {
			var out json.RawMessage
			if err := s.agent.Call(r.Context(), ipc.MethodReportGet, map[string]int{"days": days}, &out); err != nil {
				s.agentError(w, err)
				return
			}
			writeJSON(w, out)
			return
		}
		var body string
		if err := s.agent.Call(r.Context(), ipc.MethodReportCSV, map[string]int{"days": days}, &body); err != nil {
			s.agentError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="vpswatch-report.csv"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("\xef\xbb\xbf" + body))
	}
}

func (s *Server) handleApp(method string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" || len(id) > 512 {
			writeError(w, http.StatusBadRequest, "bad id")
			return
		}
		var out json.RawMessage
		if err := s.agent.Call(r.Context(), method, map[string]string{"id": id}, &out); err != nil {
			s.agentError(w, err)
			return
		}
		writeJSON(w, out)
	}
}
