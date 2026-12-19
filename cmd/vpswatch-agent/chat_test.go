package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/chat"
	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/store"
)

func chatAgent(t *testing.T) *agent {
	t.Helper()
	a, _ := settingsAgent(t)
	st, err := store.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	a.store = st
	s := a.conf().Settings()
	s.AI.Enabled, s.AI.Key = true, "sk-ant-"+strings.Repeat("x", 30)
	if _, err := a.saveSettings(s, "", "local"); err != nil {
		t.Fatal(err)
	}
	return a
}

func toolNames(tools []chat.Tool) []string {
	var out []string
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

func TestChatTools_OnlyAllowedScopesAreOffered(t *testing.T) {
	a := chatAgent(t)
	tools, off := a.chatTools(a.conf(), "ar")
	names := toolNames(tools)
	for _, hidden := range []string{"security_posture", "app_errors", "processes"} {
		if slices.Contains(names, hidden) {
			t.Errorf("%s offered by default: %v", hidden, names)
		}
	}
	if !slices.Contains(names, "server_overview") || !slices.Equal(off, []string{config.ChatScopeSecurity, config.ChatScopeAppErrors, config.ChatScopeProcesses}) {
		t.Errorf("defaults: tools=%v off=%v", names, off)
	}
	s := a.conf().Settings()
	s.AI.ChatScopes = []string{config.ChatScopeProcesses}
	if _, err := a.saveSettings(s, "", "local"); err != nil {
		t.Fatal(err)
	}
	tools, off = a.chatTools(a.conf(), "ar")
	if names = toolNames(tools); !slices.Equal(names, []string{"processes"}) || len(off) != len(config.ChatScopes)-1 {
		t.Errorf("only processes: tools=%v off=%v", names, off)
	}
}

func TestChatTools_AppCronCommandsHiddenWithoutProcessesScope(t *testing.T) {
	a := chatAgent(t)
	app := model.App{ID: "pm2:api", Name: "api", Kind: model.AppKindPM2, Cron: []model.CronEntry{{Schedule: "* * * * *", Command: "curl -H token"}}}
	a.view.SetApps([]model.App{app}, model.Overview{})
	tools, _ := a.chatTools(a.conf(), "en")
	for _, tool := range tools {
		if tool.Name != "get_app" {
			continue
		}
		out, err := tool.Run(context.Background(), json.RawMessage(`{"id":"pm2:api"}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := out.(model.App).Cron[0]; got.Command != "" || got.Schedule == "" {
			t.Errorf("cron sent: %+v", got)
		}
		if live, _ := a.view.App("pm2:api"); live.Cron[0].Command == "" {
			t.Error("hiding the command changed the live view")
		}
		return
	}
	t.Fatal("get_app not offered")
}

func TestChatSend_StoresTheTurnAndLimits(t *testing.T) {
	a := chatAgent(t)
	var got chat.Request
	a.chat.ask = func(_ context.Context, key string, req chat.Request) (chat.Reply, error) {
		got = req
		req.OnEvent(chat.Event{Type: chat.EventTool, Name: "server_overview"})
		return chat.Reply{Text: "الجواب", Tools: []string{"server_overview"}, Model: "claude-opus-5-5", InputTokens: 10, OutputTokens: 5}, nil
	}
	if _, err := a.chatSend(context.Background(), chatSendParams{Text: "  "}); !errors.Is(err, ipc.ErrInvalid) {
		t.Errorf("empty text: %v", err)
	}
	if _, err := a.chatSend(context.Background(), chatSendParams{Text: strings.Repeat("x", chat.MaxQuestion+1)}); !errors.Is(err, ipc.ErrInvalid) {
		t.Errorf("long text: %v", err)
	}
	if _, err := a.chatSend(context.Background(), chatSendParams{ConversationID: 99, Text: "hi"}); !errors.Is(err, ipc.ErrNotFound) {
		t.Errorf("unknown conversation: %v", err)
	}
	first, err := a.chatSend(context.Background(), chatSendParams{Text: "ليه السيرفر بطيء؟", Page: "/apps", Lang: "xx"})
	if err != nil || first.ConversationID == 0 || first.Message.Text != "الجواب" {
		t.Fatalf("first: %+v %v", first, err)
	}
	if got.Lang != "ar" || got.Page != "/apps" || len(got.History) != 0 || len(got.Off) != 3 {
		t.Errorf("request: %+v", got)
	}
	if _, err := a.chatSend(context.Background(), chatSendParams{ConversationID: first.ConversationID, Text: "وبعدين؟"}); err != nil {
		t.Fatal(err)
	}
	if len(got.History) != 2 || got.History[0].Text != "ليه السيرفر بطيء؟" {
		t.Errorf("history: %+v", got.History)
	}
	c, err := a.store.Conversation(context.Background(), first.ConversationID)
	if err != nil || len(c.Messages) != 4 || c.Title != "ليه السيرفر بطيء؟" || c.Messages[1].Tools[0] != "server_overview" {
		t.Fatalf("stored: %+v %v", c, err)
	}
	a.chat.ask = func(context.Context, string, chat.Request) (chat.Reply, error) {
		return chat.Reply{}, errors.New("chat: the tool limit for this answer was reached")
	}
	limited := false
	for range chatsPerHour {
		if _, err := a.chatSend(context.Background(), chatSendParams{Text: "x"}); err != nil && strings.Contains(err.Error(), "hourly limit") {
			limited = true
		} else if err != nil && strings.HasPrefix(err.Error(), "chat:") {
			t.Errorf("prefix kept: %v", err)
		}
	}
	if !limited {
		t.Error("chat was never rate limited")
	}
	list, _ := a.store.Conversations(context.Background(), 10)
	if len(list) != 1 {
		t.Errorf("failed sends must not store conversations: %d", len(list))
	}
}

func TestChatSend_OffOrNoStore(t *testing.T) {
	a := chatAgent(t)
	s := a.conf().Settings()
	s.AI.Enabled = false
	if _, err := a.saveSettings(s, "", "local"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.chatSend(context.Background(), chatSendParams{Text: "hi"}); err == nil || !strings.Contains(err.Error(), "turned off") {
		t.Errorf("off: %v", err)
	}
	s.AI.Enabled = true
	if _, err := a.saveSettings(s, "", "local"); err != nil {
		t.Fatal(err)
	}
	a.store = nil
	if _, err := a.chatSend(context.Background(), chatSendParams{Text: "hi"}); err == nil || !strings.Contains(err.Error(), "store") {
		t.Errorf("no store: %v", err)
	}
}

func TestChatHandlers_DeleteOneAndAll(t *testing.T) {
	a := chatAgent(t)
	a.chat.ask = func(context.Context, string, chat.Request) (chat.Reply, error) { return chat.Reply{Text: "ok"}, nil }
	ctx := context.Background()
	one, _ := a.chatSend(ctx, chatSendParams{Text: "a"})
	if _, err := a.chatSend(ctx, chatSendParams{Text: "b"}); err != nil {
		t.Fatal(err)
	}
	h := map[string]ipc.Handler{}
	a.chatHandlers(h)
	if _, err := h[ipc.MethodChatDelete](ctx, json.RawMessage(`{}`)); !errors.Is(err, ipc.ErrInvalid) {
		t.Errorf("empty delete: %v", err)
	}
	if _, err := h[ipc.MethodChatDelete](ctx, json.RawMessage(`{"id":`+jsonInt(one.ConversationID)+`}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := h[ipc.MethodChatGet](ctx, json.RawMessage(`{"id":`+jsonInt(one.ConversationID)+`}`)); !errors.Is(err, ipc.ErrNotFound) {
		t.Errorf("deleted conversation still there: %v", err)
	}
	out, err := h[ipc.MethodChatDelete](ctx, json.RawMessage(`{"all":true}`))
	if err != nil || out.(map[string]int64)["deleted"] != 1 {
		t.Errorf("delete all: %v %v", out, err)
	}
	list, _ := h[ipc.MethodChatList](ctx, nil)
	if len(list.([]model.ChatConversation)) != 0 {
		t.Errorf("left: %v", list)
	}
}

func jsonInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestChatTools_SecurityAndFindingsStayBehindTheirScopes(t *testing.T) {
	a := chatAgent(t)
	a.view.SetApps(nil, model.Overview{Insights: []model.Insight{{ID: "ports", Kind: analyze.InsightExposed}, {ID: "disk", Kind: "disk_filling"}}})
	run := func(name string) string {
		tools, _ := a.chatTools(a.conf(), "en")
		for _, tool := range tools {
			if tool.Name == name {
				out, err := tool.Run(context.Background(), json.RawMessage(`{}`))
				if err != nil {
					t.Fatal(err)
				}
				b, _ := json.Marshal(out)
				return string(b)
			}
		}
		t.Fatalf("%s not offered", name)
		return ""
	}
	if got := run("server_overview"); strings.Contains(got, "ports") || !strings.Contains(got, "disk") {
		t.Errorf("security insight sent with the scope off: %s", got)
	}
	events := []model.Event{{Kind: model.EventFindingOpened, Text: model.Text{EN: "log evidence"}}, {Kind: model.EventAccountAdded, Text: model.Text{EN: "new admin"}}, {Kind: model.EventAppRestarted, Detail: "raw detail", Text: model.Text{EN: "api restarted"}}}
	got := chatEvents(events, a.conf().AI, "en")
	if len(got) != 1 || got[0].Text != "api restarted" {
		t.Errorf("events with scopes off: %+v", got)
	}
	s := a.conf().Settings()
	s.AI.ChatScopes = config.ChatScopes
	if _, err := a.saveSettings(s, "", "local"); err != nil {
		t.Fatal(err)
	}
	if got := run("server_overview"); !strings.Contains(got, "ports") {
		t.Errorf("security insight missing with the scope on: %s", got)
	}
	if got := chatEvents(events, a.conf().AI, "en"); len(got) != 3 {
		t.Errorf("events with every scope on: %+v", got)
	}
}

func TestChatSend_OneAnswerAtATime(t *testing.T) {
	a := chatAgent(t)
	inside, release := make(chan struct{}), make(chan struct{})
	a.chat.ask = func(context.Context, string, chat.Request) (chat.Reply, error) {
		close(inside)
		<-release
		return chat.Reply{Text: "ok"}, nil
	}
	done := make(chan error)
	go func() {
		_, err := a.chatSend(context.Background(), chatSendParams{Text: "first"})
		done <- err
	}()
	<-inside
	if _, err := a.chatSend(context.Background(), chatSendParams{Text: "second"}); err == nil || !strings.Contains(err.Error(), "still being written") {
		t.Errorf("second send while busy: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestProposeWatch_ChecksTheTargetAndConvertsMegabytes(t *testing.T) {
	a := chatAgent(t)
	a.view.SetApps([]model.App{{ID: "pm2:api", Name: "api"}}, model.Overview{})
	w, err := a.proposeWatch(a.conf(), json.RawMessage(`{"target":"app:pm2:api","metric":"ram_bytes","op":"above","value":1024,"for_minutes":5,"severity":"warning"}`))
	if err != nil || w.Value != 1<<30 || w.For != 5*time.Minute || w.ID != "" {
		t.Fatalf("proposal %+v %v", w, err)
	}
	for _, bad := range []string{
		`{"target":"app:ghost","metric":"down","severity":"critical"}`,
		`{"target":"project:nope","metric":"down","severity":"critical"}`,
		`{"target":"app:pm2:api","metric":"cpu_pct","op":"above","value":400,"severity":"warning"}`,
		`{"target":"app:pm2:api","metric":"disk","op":"above","value":1,"severity":"warning"}`,
	} {
		if _, err := a.proposeWatch(a.conf(), json.RawMessage(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	down, err := a.proposeWatch(a.conf(), json.RawMessage(`{"target":"app:pm2:api","metric":"down","op":"above","value":3,"severity":"critical"}`))
	if err != nil || down.Op != "" || down.Value != 0 {
		t.Errorf("down ignores op and value: %+v %v", down, err)
	}
}
