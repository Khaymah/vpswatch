package classify

import (
	_ "embed"
	"fmt"
	"io"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Khaymah/vpswatch/internal/model"
)

//go:embed signatures.yaml
var defaultSignatures []byte

type Signature struct {
	Kind  model.Kind `yaml:"kind"`
	Match Match      `yaml:"match"`
}

type Match struct {
	Unit    []string `yaml:"unit"`
	Exe     []string `yaml:"exe"`
	Comm    []string `yaml:"comm"`
	Cmdline []string `yaml:"cmdline"`
	Ports   []uint16 `yaml:"ports"`
}

const (
	weightUnit    = 3
	weightExe     = 3
	weightComm    = 2
	weightCmdline = 2
	weightPort    = 1
	minScore      = 2
)

type compiled struct {
	kind     model.Kind
	unit     []*regexp.Regexp
	exe      []*regexp.Regexp
	comm     []*regexp.Regexp
	cmdline  []*regexp.Regexp
	ports    []uint16
	maxScore int
}

func Load(r io.Reader) ([]Signature, error) {
	var doc struct {
		Signatures []Signature `yaml:"signatures"`
	}
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("classify: parse signatures: %w", err)
	}
	return doc.Signatures, nil
}

func compile(sigs []Signature) ([]compiled, error) {
	out := make([]compiled, 0, len(sigs))
	for i, s := range sigs {
		if s.Kind == "" {
			return nil, fmt.Errorf("classify: signature %d: kind is empty", i)
		}
		c := compiled{kind: s.Kind, ports: s.Match.Ports}
		c.unit, c.maxScore = globs(s.Match.Unit), c.maxScore+weightIf(s.Match.Unit, weightUnit)
		c.exe, c.maxScore = globs(s.Match.Exe), c.maxScore+weightIf(s.Match.Exe, weightExe)
		c.comm, c.maxScore = globs(s.Match.Comm), c.maxScore+weightIf(s.Match.Comm, weightComm)
		c.cmdline, c.maxScore = globs(s.Match.Cmdline), c.maxScore+weightIf(s.Match.Cmdline, weightCmdline)
		if len(s.Match.Ports) > 0 {
			c.maxScore += weightPort
		}
		if c.maxScore == 0 {
			return nil, fmt.Errorf("classify: signature %d (%s): match is empty", i, s.Kind)
		}
		out = append(out, c)
	}
	return out, nil
}

func weightIf(patterns []string, w int) int {
	if len(patterns) == 0 {
		return 0
	}
	return w
}

func globs(patterns []string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		q := regexp.QuoteMeta(p)
		q = strings.ReplaceAll(q, `\*`, `.*`)
		q = strings.ReplaceAll(q, `\?`, `.`)
		out[i] = regexp.MustCompile(`(?s)^` + q + `$`)
	}
	return out
}

func anyMatch(res []*regexp.Regexp, s string) bool {
	if s == "" {
		return false
	}
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}
