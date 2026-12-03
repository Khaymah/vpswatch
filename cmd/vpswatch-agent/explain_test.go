package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

func TestExplainInsight_OffByDefaultRedactedCachedAndLimited(t *testing.T) {
	a, _ := settingsAgent(t)
	insight := model.Insight{ID: "disk_waste", Kind: "disk_waste", Severity: model.SeverityInfo, Title: model.Text{AR: "يمكن تحرير مساحة", EN: "space can be freed"},
		Items: []model.InsightItem{{Subject: "/www/wwwroot/client-x/logs/app.log", Detail: model.Text{EN: "3 GiB"}}}}
	a.view.SetApps(nil, model.Overview{At: time.Now(), Insights: []model.Insight{insight}})
	if _, err := a.explainInsight(context.Background(), "disk_waste", "ar"); !errors.Is(err, ipc.ErrInvalid) || !strings.Contains(err.Error(), "turned off") {
		t.Fatalf("off by default: %v", err)
	}
	s := a.conf().Settings()
	s.AI.Enabled, s.AI.PrivatePaths = true, []string{"/www/wwwroot/client-x"}
	if _, err := a.saveSettings(s, "", "local"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.explainInsight(context.Background(), "disk_waste", "ar"); err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("no key: %v", err)
	}
	s = a.conf().Settings()
	s.AI.Key = "sk-ant-" + strings.Repeat("x", 30)
	view, err := a.saveSettings(s, "", "local")
	if err != nil || !view.Settings.AI.KeySet || view.Settings.AI.Key != "" {
		t.Fatalf("saving the key: %v %+v", err, view.Settings.AI)
	}
	s.AI.Key = "not a key"
	if _, err := a.saveSettings(s, "", "local"); err == nil {
		t.Error("a malformed key was accepted")
	}
	calls := 0
	var gotEvidence, gotKey string
	a.explain.call = func(_ context.Context, key, _, evidence, _ string) (string, error) {
		calls++
		gotEvidence, gotKey = evidence, key
		return "شرح", nil
	}
	first, err := a.explainInsight(context.Background(), "disk_waste", "en")
	if err != nil || first.Text != "شرح" || first.Cached || first.Model != "claude-opus-5-5" {
		t.Fatalf("first call: %+v %v", first, err)
	}
	if strings.Contains(gotEvidence, "client-x") || !strings.Contains(gotEvidence, "[private]") || !strings.HasPrefix(gotKey, "sk-ant-") {
		t.Errorf("evidence sent to the model: %q", gotEvidence)
	}
	if again, err := a.explainInsight(context.Background(), "disk_waste", "en"); err != nil || !again.Cached || calls != 1 {
		t.Errorf("second call should come from the cache: %+v %v calls=%d", again, err, calls)
	}
	if _, err := a.explainInsight(context.Background(), "nope", "en"); !errors.Is(err, ipc.ErrNotFound) {
		t.Errorf("unknown insight: %v", err)
	}
	a.explain.call = func(context.Context, string, string, string, string) (string, error) {
		return "", errors.New("explain: the API key was rejected")
	}
	limited := false
	for i := 0; i < explainsPerHour+2; i++ {
		a.view.SetApps(nil, model.Overview{At: time.Now(), Insights: []model.Insight{{ID: "disk_waste", Kind: "disk_waste", Title: model.Text{EN: strings.Repeat("v", i+1)}}}})
		_, err := a.explainInsight(context.Background(), "disk_waste", "en")
		if err != nil && strings.Contains(err.Error(), "hourly limit") {
			limited = true
		}
	}
	if !limited {
		t.Error("explanations were never rate limited")
	}
	if secrets := a.secrets(); secrets[config.AISecretID] == "" {
		t.Error("the key was dropped from the secrets file")
	}
}
