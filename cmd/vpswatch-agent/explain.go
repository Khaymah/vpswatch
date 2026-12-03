package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/alert"
	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/explain"
	"github.com/Khaymah/vpswatch/internal/ipc"
)

const (
	explainsPerHour = 10
	explainCacheFor = time.Hour
	explainCacheMax = 100
)

type explained struct {
	text string
	at   time.Time
}

type explainState struct {
	mu    sync.Mutex
	calls []time.Time
	cache map[string]explained
	call  func(ctx context.Context, key, model, evidence, lang string) (string, error)
}

type explainResult struct {
	Text   string `json:"text"`
	Model  string `json:"model"`
	Cached bool   `json:"cached"`
}

func callModel(ctx context.Context, key, model, evidence, lang string) (string, error) {
	client := alert.PublicClient()
	client.Timeout = 2 * time.Minute
	return explain.New(key, client).Explain(ctx, model, evidence, lang)
}

func (a *agent) explainInsight(ctx context.Context, id, lang string) (explainResult, error) {
	conf := a.conf()
	if lang != "en" {
		lang = "ar"
	}
	if !conf.AI.Enabled {
		return explainResult{}, ipc.Invalid(errors.New("explain: AI explanations are turned off in Settings"))
	}
	key := a.secrets()[config.AISecretID]
	if key == "" {
		return explainResult{}, ipc.Invalid(errors.New("explain: add your API key in Settings first"))
	}
	var evidence string
	found := false
	for _, i := range a.view.Overview().Insights {
		if i.ID == id {
			evidence, found = explain.Evidence(i, lang, conf.AI.PrivatePaths), true
			break
		}
	}
	if !found {
		return explainResult{}, ipc.ErrNotFound
	}
	cacheKey := conf.AI.Model + "|" + lang + "|" + evidence
	now := time.Now()
	st := &a.explain
	st.mu.Lock()
	if c, ok := st.cache[cacheKey]; ok && now.Sub(c.at) < explainCacheFor {
		st.mu.Unlock()
		return explainResult{Text: c.text, Model: conf.AI.Model, Cached: true}, nil
	}
	cut := 0
	for cut < len(st.calls) && now.Sub(st.calls[cut]) >= time.Hour {
		cut++
	}
	st.calls = st.calls[cut:]
	if len(st.calls) >= explainsPerHour {
		st.mu.Unlock()
		return explainResult{}, ipc.Invalid(errors.New("explain: the hourly limit of explanations is reached, try again later"))
	}
	st.calls = append(st.calls, now)
	call := st.call
	st.mu.Unlock()
	if call == nil {
		call = callModel
	}
	text, err := call(ctx, key, conf.AI.Model, evidence, lang)
	if err != nil {
		return explainResult{}, ipc.Invalid(errors.New(strings.TrimPrefix(err.Error(), "explain: ")))
	}
	st.mu.Lock()
	if st.cache == nil || len(st.cache) >= explainCacheMax {
		st.cache = map[string]explained{}
	}
	st.cache[cacheKey] = explained{text: text, at: now}
	st.mu.Unlock()
	return explainResult{Text: text, Model: conf.AI.Model}, nil
}

func (a *agent) explainHandlers(h map[string]ipc.Handler) {
	h[ipc.MethodInsightExplain] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p struct {
			ID   string `json:"id"`
			Lang string `json:"lang"`
		}
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.explainInsight(ctx, p.ID, p.Lang)
	}
}
