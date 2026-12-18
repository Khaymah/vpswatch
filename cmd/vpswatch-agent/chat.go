package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Khaymah/vpswatch/internal/alert"
	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/chat"
	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/store"
)

const (
	chatsPerHour   = 20
	chatTitleRunes = 80
	chatListLimit  = 200
	chatTopProcs   = 25
	chatEventLimit = 50
)

type chatState struct {
	mu    sync.Mutex
	busy  bool
	calls []time.Time
	ask   func(ctx context.Context, key string, req chat.Request) (chat.Reply, error)
}

type chatSent struct {
	ConversationID int64             `json:"conversation_id"`
	Message        model.ChatMessage `json:"message"`
}

func askModel(ctx context.Context, key string, req chat.Request) (chat.Reply, error) {
	return chat.New(key, alert.SlowPublicClient(chatWithin)).Ask(ctx, req)
}

const chatWithin = 3*time.Minute + 30*time.Second

func chatErr(err error) error {
	msg := strings.TrimPrefix(strings.TrimPrefix(err.Error(), "explain: "), "chat: ")
	return ipc.Invalid(errors.New(msg))
}

func pick(t model.Text, lang string) string {
	if lang == "en" {
		return t.EN
	}
	return t.AR
}

type chatInsight struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Severity string   `json:"severity"`
	Title    string   `json:"title"`
	Why      string   `json:"why"`
	Action   string   `json:"action"`
	Commands []string `json:"commands,omitempty"`
	Items    []string `json:"items,omitempty"`
}

type chatAppRow struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	State       string   `json:"state"`
	CPUPct      float64  `json:"cpu_pct_of_server"`
	RSSBytes    uint64   `json:"mem_anon_bytes"`
	Restarts    int      `json:"restarts"`
	Unused      bool     `json:"unused"`
	Domains     []string `json:"domains,omitempty"`
	LastUsedAt  string   `json:"last_used_at,omitempty"`
	StateDetail string   `json:"state_detail,omitempty"`
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

var chatSecurityKinds = []string{analyze.InsightExposed, analyze.InsightSSHPassword, analyze.InsightSSHRoot, analyze.InsightSSHNewLogin, analyze.InsightUpdates, analyze.InsightEOL, analyze.InsightNoBackup, analyze.InsightHygiene, analyze.InsightCertExpiring, analyze.InsightCertProblem}

type chatEvent struct {
	At       string `json:"at"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Group    string `json:"group,omitempty"`
	Text     string `json:"text"`
}

func chatEvents(list []model.Event, ai config.AI, lang string) []chatEvent {
	out := make([]chatEvent, 0, len(list))
	for _, e := range list {
		switch e.Kind {
		case model.EventFindingOpened, model.EventFindingResolved:
			if !ai.ChatAllows(config.ChatScopeAppErrors) {
				continue
			}
		case model.EventAccountAdded:
			if !ai.ChatAllows(config.ChatScopeSecurity) {
				continue
			}
		}
		out = append(out, chatEvent{At: stamp(e.At), Kind: e.Kind, Severity: e.Severity, Group: e.GroupKey, Text: pick(e.Text, lang)})
	}
	return out
}

func (a *agent) chatTools(conf config.Config, lang string) ([]chat.Tool, []string) {
	idProp := map[string]any{"id": map[string]any{"type": "string", "description": "The app id from list_apps."}}
	watchProps := map[string]any{
		"target":      map[string]any{"type": "string", "description": "app:<app id> or project:<project name>."},
		"metric":      map[string]any{"type": "string", "enum": model.WatchMetrics},
		"op":          map[string]any{"type": "string", "enum": []string{model.WatchAbove, model.WatchBelow}},
		"value":       map[string]any{"type": "number"},
		"for_minutes": map[string]any{"type": "integer", "description": "How long the condition must hold before the alert, 0 to 1440."},
		"severity":    map[string]any{"type": "string", "enum": []string{model.SeverityInfo, model.SeverityWarning, model.SeverityCritical}},
	}
	all := []chat.Tool{
		{Name: "server_overview", Scope: config.ChatScopeSummary, Description: "The server's overall state and the current problems vpswatch found, each with why it matters, what to do and ready commands.", Run: func(context.Context, json.RawMessage) (any, error) {
			o := a.view.Overview()
			out := struct {
				Level    string        `json:"level"`
				Summary  string        `json:"summary"`
				Problems []chatInsight `json:"problems"`
				Capacity any           `json:"capacity"`
				Apps     any           `json:"app_counts"`
			}{Level: o.Level.String(), Summary: pick(o.Summary, lang), Capacity: o.Capacity, Apps: o.AppCounts, Problems: []chatInsight{}}
			for _, i := range o.Insights {
				if !conf.AI.ChatAllows(config.ChatScopeSecurity) && slices.Contains(chatSecurityKinds, i.Kind) {
					continue
				}
				ci := chatInsight{ID: i.ID, Kind: i.Kind, Severity: i.Severity, Title: pick(i.Title, lang), Why: pick(i.Why, lang), Action: pick(i.Action, lang), Commands: i.Commands}
				for _, it := range i.Items {
					ci.Items = append(ci.Items, it.Subject+": "+pick(it.Detail, lang))
				}
				out.Problems = append(out.Problems, ci)
			}
			return out, nil
		}},
		{Name: "server_now", Scope: config.ChatScopeSummary, Description: "The server's live numbers: CPU (percent of all cores), memory, load, pressure, disks and network.", Run: func(context.Context, json.RawMessage) (any, error) {
			return a.view.Snapshot().Host, nil
		}},
		{Name: "list_apps", Scope: config.ChatScopeApps, Description: "Every app on the server (pm2, systemd services, sites, processes) with its state, CPU, memory and domains.", Run: func(context.Context, json.RawMessage) (any, error) {
			rows := []chatAppRow{}
			for _, app := range a.view.Apps() {
				row := chatAppRow{ID: app.ID, Name: app.Name, Kind: app.Kind, State: app.State.String(), CPUPct: app.CPUPct, RSSBytes: app.Mem.AnonBytes, Restarts: app.Restarts, Unused: app.Unused, LastUsedAt: stamp(app.LastUsedAt), StateDetail: pick(app.StateDetail, lang)}
				for _, d := range app.Domains {
					row.Domains = append(row.Domains, d.Name)
				}
				rows = append(rows, row)
			}
			return rows, nil
		}},
		{Name: "get_app", Scope: config.ChatScopeApps, Description: "Full details of one app: state and why, ports, domains with traffic and errors, cron jobs, memory breakdown, restarts.", Properties: idProp, Required: []string{"id"}, Run: func(_ context.Context, raw json.RawMessage) (any, error) {
			var p struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			app, ok := a.view.App(p.ID)
			if !ok {
				return nil, errors.New("no app with this id, call list_apps first")
			}
			if !conf.AI.ChatAllows(config.ChatScopeProcesses) {
				app.Cron = slices.Clone(app.Cron)
				for i := range app.Cron {
					app.Cron[i].Command = ""
				}
			}
			return app, nil
		}},
		{Name: "propose_watch", Scope: config.ChatScopeApps, Description: "Check a watch the owner asked for and return it as a block to show them. It saves nothing. target is app:<id from list_apps> or project:<project name>. value units: ram_bytes in megabytes, cpu_pct and error_pct in percent, requests_24h as a count; down needs no op or value.", Properties: watchProps, Required: []string{"target", "metric", "severity"}, Run: func(_ context.Context, raw json.RawMessage) (any, error) {
			w, err := a.proposeWatch(conf, raw)
			if err != nil {
				return nil, err
			}
			b, _ := json.Marshal(w)
			return "Copy this block into your answer unchanged:\n```vpswatch-watch\n" + string(b) + "\n```", nil
		}},
		{Name: "list_actions", Scope: config.ChatScopeApps, Description: "The restart and reload actions the owner allowed on this server, with the exact command each one runs, and whether they can run now.", Run: func(context.Context, json.RawMessage) (any, error) {
			v := a.actionsList()
			v.History = nil
			return v, nil
		}},
		{Name: "propose_action", Scope: config.ChatScopeApps, Description: "Return one allowed action (id from list_actions) as a block the owner can run with a button. It runs nothing.", Properties: idProp, Required: []string{"id"}, Run: func(_ context.Context, raw json.RawMessage) (any, error) {
			var p struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			l, _, err := a.actionsAvailable()
			if err != nil {
				return nil, err
			}
			x, ok := l.Find(p.ID)
			if !ok {
				return nil, errors.New("no allowed action with this id, call list_actions first; only the owner can add actions")
			}
			b, _ := json.Marshal(map[string]string{"id": x.ID})
			return "Copy this block into your answer unchanged:\n```vpswatch-action\n" + string(b) + "\n```", nil
		}},
		{Name: "list_spikes", Scope: config.ChatScopeIncidents, Description: "Recent CPU spikes (incidents): when, how high, the cause and the culprit groups.", Run: func(context.Context, json.RawMessage) (any, error) {
			list := a.view.Incidents()
			for i := range list {
				list[i].NewProcs = nil
			}
			return list, nil
		}},
		{Name: "get_spike", Scope: config.ChatScopeIncidents, Description: "One CPU spike in depth: the likely trigger, events before and during it, sites hit and whether it repeats.", Properties: map[string]any{"id": map[string]any{"type": "integer", "description": "The spike id from list_spikes."}}, Required: []string{"id"}, Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var p idParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			inc, ok := a.view.Incident(p.ID)
			if !ok {
				return nil, errors.New("no spike with this id, call list_spikes first")
			}
			inc.NewProcs = nil
			v := a.incidentView(ctx, inc)
			if v.Trigger.Kind == model.TriggerCron && !conf.AI.ChatAllows(config.ChatScopeProcesses) {
				v.Trigger.Evidence = nil
			}
			return struct {
				incidentView
				Before []chatEvent `json:"before"`
				During []chatEvent `json:"during"`
			}{v, chatEvents(v.Before, conf.AI, lang), chatEvents(v.During, conf.AI, lang)}, nil
		}},
		{Name: "list_events", Scope: config.ChatScopeEvents, Description: "The newest events of the last 7 days: restarts, deploys, config file changes, crashes, logins, spikes.", Run: func(ctx context.Context, _ json.RawMessage) (any, error) {
			list, err := a.events(ctx, eventsParams{Limit: chatEventLimit})
			if err != nil {
				return nil, err
			}
			return chatEvents(list, conf.AI, lang), nil
		}},
		{Name: "security_posture", Scope: config.ChatScopeSecurity, Description: "Security state: site checks and certificates, ports open to the internet, firewall, SSH settings and failed logins, pending updates, backups.", Run: func(context.Context, json.RawMessage) (any, error) {
			return a.currentPosture(), nil
		}},
		{Name: "app_errors", Scope: config.ChatScopeAppErrors, Description: "The repeated error messages in one app's logs (pm2 logs, nginx error log or the service journal), with counts.", Properties: idProp, Required: []string{"id"}, Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var p struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			app, ok := a.view.App(p.ID)
			if !ok {
				return nil, errors.New("no app with this id, call list_apps first")
			}
			if app.Kind == model.AppKindSystemd {
				se, err := a.serviceErrors(ctx, app.Name)
				if err != nil {
					return nil, err
				}
				return se.Groups, nil
			}
			an, err := a.appAnalysis(ctx, p.ID)
			if err != nil {
				return nil, err
			}
			return struct {
				Errors []model.LogErrorGroup `json:"errors"`
				Hours  []model.HourCount     `json:"error_hours"`
			}{an.LogErrors, an.ErrorHours}, nil
		}},
		{Name: "processes", Scope: config.ChatScopeProcesses, Description: "The busiest processes right now by CPU and memory, with their command lines (secrets already masked).", Run: func(context.Context, json.RawMessage) (any, error) {
			procs := slices.Clone(a.view.Snapshot().Procs)
			slices.SortFunc(procs, func(x, y model.Proc) int {
				return cmp.Or(cmp.Compare(y.CPUPct, x.CPUPct), cmp.Compare(y.RSSBytes, x.RSSBytes))
			})
			if len(procs) > chatTopProcs {
				procs = procs[:chatTopProcs]
			}
			return procs, nil
		}},
	}
	var tools []chat.Tool
	var off []string
	for _, t := range all {
		if conf.AI.ChatAllows(t.Scope) {
			tools = append(tools, t)
		}
	}
	for _, s := range config.ChatScopes {
		if !conf.AI.ChatAllows(s) {
			off = append(off, s)
		}
	}
	return tools, off
}

func (a *agent) chatAllowed(now time.Time) bool {
	st := &a.chat
	st.mu.Lock()
	defer st.mu.Unlock()
	cut := 0
	for cut < len(st.calls) && now.Sub(st.calls[cut]) >= time.Hour {
		cut++
	}
	st.calls = st.calls[cut:]
	if len(st.calls) >= chatsPerHour {
		return false
	}
	st.calls = append(st.calls, now)
	return true
}

func chatTitle(text string) string {
	title := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(title) <= chatTitleRunes {
		return title
	}
	r := []rune(title)
	return string(r[:chatTitleRunes]) + "…"
}

type chatSendParams struct {
	ConversationID int64  `json:"conversation_id"`
	Text           string `json:"text"`
	Page           string `json:"page"`
	Lang           string `json:"lang"`
}

func (a *agent) chatSend(ctx context.Context, p chatSendParams) (chatSent, error) {
	conf := a.conf()
	if p.Lang != "en" {
		p.Lang = "ar"
	}
	if !conf.AI.Enabled {
		return chatSent{}, ipc.Invalid(errors.New("the AI assistant is turned off in Settings"))
	}
	key := a.secrets()[config.AISecretID]
	if key == "" {
		return chatSent{}, ipc.Invalid(errors.New("add your API key in Settings first"))
	}
	if a.store == nil {
		return chatSent{}, ipc.Invalid(errors.New("the chat needs the history store, which is not available"))
	}
	text := strings.TrimSpace(p.Text)
	if text == "" || len(text) > chat.MaxQuestion || !utf8.ValidString(text) {
		return chatSent{}, ipc.Invalid(errors.New("the message must be between 1 and 4000 characters"))
	}
	var past []model.ChatMessage
	if p.ConversationID != 0 {
		c, err := a.store.Conversation(ctx, p.ConversationID)
		if errors.Is(err, store.ErrNoConversation) {
			return chatSent{}, ipc.ErrNotFound
		}
		if err != nil {
			return chatSent{}, err
		}
		past = c.Messages
	}
	st := &a.chat
	st.mu.Lock()
	if st.busy {
		st.mu.Unlock()
		return chatSent{}, ipc.Invalid(errors.New("another chat answer is still being written, wait for it"))
	}
	st.busy = true
	st.mu.Unlock()
	defer func() {
		st.mu.Lock()
		st.busy = false
		st.mu.Unlock()
	}()
	now := time.Now()
	if !a.chatAllowed(now) {
		return chatSent{}, ipc.Invalid(errors.New("the hourly limit of chat messages is reached, try again later"))
	}
	tools, off := a.chatTools(conf, p.Lang)
	ask := a.chat.ask
	if ask == nil {
		ask = askModel
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	onEvent := func(e chat.Event) {
		if ipc.Emit(ctx, e) != nil {
			stop()
		}
	}
	reply, err := ask(ctx, key, chat.Request{OnEvent: onEvent, Model: conf.AI.Model, Lang: p.Lang, History: past, Question: text, Page: p.Page, Tools: tools, Off: off, Private: conf.AI.PrivatePaths})
	if err != nil {
		return chatSent{}, chatErr(err)
	}
	answer := model.ChatMessage{Role: model.ChatAssistant, Text: reply.Text, Tools: reply.Tools, Model: reply.Model, InputTokens: reply.InputTokens, OutputTokens: reply.OutputTokens, At: time.Now()}
	id, err := a.store.SaveChat(ctx, p.ConversationID, chatTitle(text), model.ChatMessage{Role: model.ChatUser, Text: text, At: now}, answer)
	if errors.Is(err, store.ErrNoConversation) {
		return chatSent{}, ipc.ErrNotFound
	}
	if err != nil {
		return chatSent{}, err
	}
	return chatSent{ConversationID: id, Message: answer}, nil
}

func (a *agent) chatHandlers(h map[string]ipc.Handler) {
	needStore := func() error {
		if a.store == nil {
			return ipc.Invalid(errors.New("the chat needs the history store, which is not available"))
		}
		return nil
	}
	h[ipc.MethodChatList] = func(ctx context.Context, _ json.RawMessage) (any, error) {
		if a.store == nil {
			return []model.ChatConversation{}, nil
		}
		list, err := a.store.Conversations(ctx, chatListLimit)
		if list == nil && err == nil {
			list = []model.ChatConversation{}
		}
		return list, err
	}
	h[ipc.MethodChatGet] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p idParams
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		if err := needStore(); err != nil {
			return nil, err
		}
		c, err := a.store.Conversation(ctx, p.ID)
		if errors.Is(err, store.ErrNoConversation) {
			return nil, ipc.ErrNotFound
		}
		return c, err
	}
	h[ipc.MethodChatSend] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p chatSendParams
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.chatSend(ctx, p)
	}
	h[ipc.MethodChatDelete] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p struct {
			ID  int64 `json:"id"`
			All bool  `json:"all"`
		}
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		if err := needStore(); err != nil {
			return nil, err
		}
		if p.ID <= 0 && !p.All {
			return nil, ipc.Invalid(errors.New("give a conversation id or all"))
		}
		if p.All {
			p.ID = 0
		}
		n, err := a.store.DeleteConversations(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if n == 0 && p.ID != 0 {
			return nil, ipc.ErrNotFound
		}
		return map[string]int64{"deleted": n}, nil
	}
}

func (a *agent) proposeWatch(conf config.Config, raw json.RawMessage) (model.Watch, error) {
	var p struct {
		Target     string  `json:"target"`
		Metric     string  `json:"metric"`
		Op         string  `json:"op"`
		Value      float64 `json:"value"`
		ForMinutes int     `json:"for_minutes"`
		Severity   string  `json:"severity"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return model.Watch{}, err
	}
	w := model.Watch{ID: "new", Target: p.Target, Metric: p.Metric, Op: p.Op, Value: p.Value, For: time.Duration(p.ForMinutes) * time.Minute, Severity: p.Severity}
	if w.Metric == model.WatchRAMBytes {
		w.Value = math.Round(p.Value * (1 << 20))
	}
	if w.Metric == model.WatchDown {
		w.Op, w.Value = "", 0
	}
	if err := config.ValidateWatch(w); err != nil {
		return model.Watch{}, err
	}
	if id, ok := strings.CutPrefix(w.Target, model.WatchTargetApp); ok {
		if _, found := a.view.App(id); !found {
			return model.Watch{}, errors.New("no app with this id, call list_apps first")
		}
	} else if name := strings.TrimPrefix(w.Target, model.WatchTargetProject); !slices.ContainsFunc(conf.Projects, func(p config.Project) bool { return p.Name == name }) {
		return model.Watch{}, errors.New("no project with this name; the owner defines projects in Settings")
	}
	w.ID = ""
	return w, nil
}
