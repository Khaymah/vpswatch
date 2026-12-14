package classify

import (
	"bytes"
	"slices"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	hitExe uint8 = 1 << iota
	hitComm
	hitCmdline
)

type Classifier struct {
	sigs []compiled
	hits map[hitKey][]uint8
}

type hitKey struct {
	key     model.ProcKey
	comm    string
	exe     string
	cmdline string
}

func New(sigs []Signature) (*Classifier, error) {
	c, err := compile(sigs)
	if err != nil {
		return nil, err
	}
	return &Classifier{sigs: c, hits: map[hitKey][]uint8{}}, nil
}

func Default() (*Classifier, error) {
	sigs, err := Load(bytes.NewReader(defaultSignatures))
	if err != nil {
		return nil, err
	}
	return New(sigs)
}

func (c *Classifier) Groups(s model.Snapshot) []model.Group {
	buckets := bucketProcs(s.Procs)
	out := make([]model.Group, 0, len(buckets))
	seen := make(map[hitKey]struct{}, len(s.Procs))
	for _, b := range buckets {
		g := aggregate(b, s.Cgroups)
		g.Kind, g.KindConfidence = c.kindOf(b, seen)
		out = append(out, g)
	}
	for k := range c.hits {
		if _, ok := seen[k]; !ok {
			delete(c.hits, k)
		}
	}
	return out
}

func (c *Classifier) kindOf(b *bucket, seen map[hitKey]struct{}) (model.Kind, float32) {
	if b.key == keyKernel {
		return model.KindKernel, 1
	}
	hits := make([]uint8, len(c.sigs))
	for _, p := range b.procs {
		for i, h := range c.procHits(p, seen) {
			hits[i] |= h
		}
	}
	best, bestScore := -1, 0
	for i := range c.sigs {
		if score := c.score(i, b, hits[i]); score > bestScore {
			best, bestScore = i, score
		}
	}
	if best >= 0 && bestScore >= minScore {
		return c.sigs[best].kind, float32(bestScore) / float32(c.sigs[best].maxScore)
	}
	if b.inUser {
		return model.KindUserSession, 0.5
	}
	return model.KindUnknown, 0
}

func (c *Classifier) score(i int, b *bucket, hits uint8) int {
	sig := &c.sigs[i]
	score := 0
	if anyMatch(sig.unit, b.unit) {
		score += weightUnit
	}
	if hits&hitExe != 0 {
		score += weightExe
	}
	if hits&hitComm != 0 {
		score += weightComm
	}
	if hits&hitCmdline != 0 {
		score += weightCmdline
	}
	if slices.ContainsFunc(sig.ports, func(port uint16) bool { return slices.Contains(b.ports, port) }) {
		score += weightPort
	}
	return score
}

func (c *Classifier) procHits(p *model.Proc, seen map[hitKey]struct{}) []uint8 {
	cmd := strings.Join(p.Cmdline, " ")
	k := hitKey{key: p.Key, comm: p.Comm, exe: p.Exe, cmdline: cmd}
	seen[k] = struct{}{}
	if h, ok := c.hits[k]; ok {
		return h
	}
	exe := cleanExe(p.Exe)
	h := make([]uint8, len(c.sigs))
	for i := range c.sigs {
		sig := &c.sigs[i]
		if anyMatch(sig.exe, exe) {
			h[i] |= hitExe
		}
		if anyMatch(sig.comm, p.Comm) {
			h[i] |= hitComm
		}
		if anyMatch(sig.cmdline, cmd) {
			h[i] |= hitCmdline
		}
	}
	c.hits[k] = h
	return h
}
