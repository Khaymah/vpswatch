package watch

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrUnsupported = errors.New("watch: not supported on this platform")
	ErrNoPaths     = errors.New("watch: none of the paths exist")
)

const (
	OpCreated  = "created"
	OpDeleted  = "deleted"
	OpModified = "modified"
	OpAttrib   = "attrib"
	OpMoved    = "moved"
	OpOverflow = "overflow"
)

type Change struct {
	Path string    `json:"path"`
	Ops  []string  `json:"ops"`
	At   time.Time `json:"at"`
}

type Watcher struct {
	Root       string
	Paths      []string
	Debounce   time.Duration
	MaxWatches int
	Now        func() time.Time
}

type pending struct {
	mu      sync.Mutex
	changes map[string]*Change
	now     func() time.Time
}

func newPending(now func() time.Time) *pending {
	if now == nil {
		now = time.Now
	}
	return &pending{changes: map[string]*Change{}, now: now}
}

func (p *pending) add(path, op string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.changes[path]
	if !ok {
		c = &Change{Path: path}
		p.changes[path] = c
	}
	c.At = p.now()
	for _, o := range c.Ops {
		if o == op {
			return
		}
	}
	c.Ops = append(c.Ops, op)
}

func (p *pending) flush() []Change {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.changes) == 0 {
		return nil
	}
	out := make([]Change, 0, len(p.changes))
	for _, c := range p.changes {
		sort.Strings(c.Ops)
		out = append(out, *c)
	}
	p.changes = map[string]*Change{}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (w Watcher) display(full string) string {
	root := strings.TrimSuffix(w.Root, "/")
	if root == "" {
		return full
	}
	if rel := strings.TrimPrefix(full, root); rel != full {
		return "/" + strings.TrimPrefix(rel, "/")
	}
	return full
}

func (w Watcher) Run(ctx context.Context, emit func([]Change)) error {
	if w.Debounce <= 0 {
		w.Debounce = 2 * time.Second
	}
	if w.MaxWatches <= 0 {
		w.MaxWatches = 4096
	}
	p := newPending(w.Now)
	errc := make(chan error, 1)
	go func() { errc <- w.listen(ctx, p.add) }()
	t := time.NewTicker(w.Debounce)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			if cs := p.flush(); len(cs) > 0 {
				emit(cs)
			}
			return nil
		case err := <-errc:
			return err
		case <-t.C:
			if cs := p.flush(); len(cs) > 0 {
				emit(cs)
			}
		}
	}
}
