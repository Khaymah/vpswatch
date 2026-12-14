package alert

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	maxText  = 1800
	maxItems = 6
)

type Message struct {
	ID        string
	Host      string
	Kind      string
	Severity  string
	Title     model.Text
	Why       model.Text
	Action    model.Text
	Items     []model.InsightItem
	Commands  []string
	Recovered bool
	Test      bool
	Digest    bool
	At        time.Time
}

func FromInsight(i model.Insight, host string, at time.Time) Message {
	return Message{ID: i.ID, Host: host, Kind: i.Kind, Severity: i.Severity, Title: i.Title, Why: i.Why, Action: i.Action, Items: i.Items, Commands: i.Commands, At: at}
}

func pick(t model.Text, lang string) string {
	if lang == "en" && t.EN != "" {
		return t.EN
	}
	if t.AR != "" {
		return t.AR
	}
	return t.EN
}

type labels struct{ critical, warning, info, recovered, test, digest, why, action, commands, more string }

var labelsFor = map[string]labels{
	"ar": {"عاجل", "تحذير", "للعلم", "تم الحل", "تجربة", "التقرير الأسبوعي", "السبب", "ما العمل", "الأوامر", "وغيرها"},
	"en": {"URGENT", "WARNING", "FYI", "RESOLVED", "TEST", "WEEKLY REPORT", "Why", "What to do", "Commands", "and more"},
}

func (m Message) tag(l labels) string {
	switch {
	case m.Test:
		return l.test
	case m.Digest:
		return l.digest
	case m.Recovered:
		return l.recovered
	case m.Severity == model.SeverityCritical:
		return l.critical
	case m.Severity == model.SeverityWarning:
		return l.warning
	}
	return l.info
}

func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

func (m Message) Text(lang string) string {
	l, ok := labelsFor[lang]
	if !ok {
		lang, l = "ar", labelsFor["ar"]
	}
	var b strings.Builder
	b.WriteString("[" + m.tag(l) + "] " + m.Host + "\n")
	b.WriteString(pick(m.Title, lang))
	if m.Recovered || m.Test {
		return clip(b.String(), maxText)
	}
	if why := pick(m.Why, lang); why != "" {
		if m.Digest {
			b.WriteString("\n" + why)
		} else {
			b.WriteString("\n" + l.why + ": " + why)
		}
	}
	if action := pick(m.Action, lang); action != "" {
		b.WriteString("\n" + l.action + ": " + action)
	}
	for n, it := range m.Items {
		if n == maxItems {
			b.WriteString("\n… " + l.more)
			break
		}
		b.WriteString("\n• " + it.Subject)
		if d := pick(it.Detail, lang); d != "" {
			b.WriteString(": " + d)
		}
	}
	if len(m.Commands) > 0 {
		b.WriteString("\n" + l.commands + ":")
		for _, c := range m.Commands {
			b.WriteString("\n" + c)
		}
	}
	return clip(b.String(), maxText)
}

type payloadItem struct {
	Subject string     `json:"subject"`
	Detail  model.Text `json:"detail"`
}

type Payload struct {
	ID        string        `json:"id"`
	Host      string        `json:"host"`
	Kind      string        `json:"kind"`
	Severity  string        `json:"severity"`
	Recovered bool          `json:"recovered"`
	Test      bool          `json:"test"`
	Digest    bool          `json:"digest"`
	Title     model.Text    `json:"title"`
	Why       model.Text    `json:"why"`
	Action    model.Text    `json:"action"`
	Items     []payloadItem `json:"items"`
	Commands  []string      `json:"commands"`
	At        time.Time     `json:"at"`
}

func (m Message) Payload() Payload {
	p := Payload{ID: m.ID, Host: m.Host, Kind: m.Kind, Severity: m.Severity, Recovered: m.Recovered, Test: m.Test, Digest: m.Digest, Title: m.Title, Why: m.Why, Action: m.Action, Items: []payloadItem{}, Commands: m.Commands, At: m.At}
	for n, it := range m.Items {
		if n == 2*maxItems {
			break
		}
		p.Items = append(p.Items, payloadItem{Subject: it.Subject, Detail: it.Detail})
	}
	if p.Commands == nil {
		p.Commands = []string{}
	}
	return p
}
