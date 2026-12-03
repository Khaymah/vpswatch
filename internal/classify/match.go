package classify

import (
	"path"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	weightUnit    = 3
	weightExe     = 3
	weightComm    = 2
	weightCmdline = 1
	minConfidence = 0.3
)

type Subject struct {
	Unit    string
	Exe     string
	Comm    string
	Cmdline string
}

type Matcher struct {
	sigs []Signature
}

func NewMatcher(sigs []Signature) *Matcher { return &Matcher{sigs: sigs} }

func (m *Matcher) Match(s Subject) (model.Kind, float32) {
	best, bestConf := model.KindUnknown, float32(0)
	for _, sig := range m.sigs {
		if c := score(sig, s); c > bestConf {
			best, bestConf = sig.Kind, c
		}
	}
	if bestConf < minConfidence {
		return model.KindUnknown, 0
	}
	return best, bestConf
}

func score(sig Signature, s Subject) float32 {
	got, max := 0, 0
	check := func(patterns []string, value string, weight int, fn func(p, v string) bool) {
		if len(patterns) == 0 {
			return
		}
		max += weight
		if value == "" {
			return
		}
		for _, p := range patterns {
			if fn(p, value) {
				got += weight
				return
			}
		}
	}
	check(sig.Unit, s.Unit, weightUnit, glob)
	check(sig.Exe, s.Exe, weightExe, glob)
	check(sig.Comm, s.Comm, weightComm, glob)
	check(sig.Cmdline, s.Cmdline, weightCmdline, strings.Contains)
	if max == 0 || got == 0 {
		return 0
	}
	return float32(got) / float32(max)
}

func glob(pattern, value string) bool {
	if rest, isBase := strings.CutPrefix(pattern, "*/"); isBase {
		pattern, value = rest, path.Base(value)
	}
	ok, _ := path.Match(pattern, value)
	return ok
}
