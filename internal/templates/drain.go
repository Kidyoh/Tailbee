package templates

import (
	"strings"
	"sync"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

// Config tunes the Drain parse tree.
type Config struct {
	Depth          int     // tree depth including the length layer (default 4)
	SimThreshold   float64 // minimum token similarity to join a cluster (default 0.4)
	MaxChildren    int     // max children per internal node before routing to <*> (default 100)
	MaxPerSource   int     // max templates per container; beyond, lines join the closest (default 1000)
	WarmupDuration time.Duration
}

func (c *Config) defaults() {
	if c.Depth < 3 {
		c.Depth = 4
	}
	if c.SimThreshold <= 0 {
		c.SimThreshold = 0.4
	}
	if c.MaxChildren <= 0 {
		c.MaxChildren = 100
	}
	if c.MaxPerSource <= 0 {
		c.MaxPerSource = 1000
	}
}

// Template is a mined log pattern for one container.
type Template struct {
	ID        int64
	SourceID  int64
	Tokens    []string
	Level     model.Level // templates are partitioned by level
	Count     int64
	FirstSeen time.Time
	LastSeen  time.Time
	// Example is one raw line (truncated) that produced this template.
	Example string
}

// Text renders the template.
func (t *Template) Text() string { return strings.Join(t.Tokens, " ") }

// Templates are partitioned by source and level: "GET /x 200" and "GET /x 502" are
// different events even when their text masks to the same shape.
type rootKey struct {
	source int64
	level  model.Level
}

type node struct {
	children map[string]*node
	clusters []*Template
}

func newNode() *node { return &node{children: map[string]*node{}} }

// Miner assigns lines to templates. Safe for concurrent use.
type Miner struct {
	cfg Config

	mu     sync.Mutex
	roots  map[rootKey]map[int]*node // (source, level) -> token count -> prefix tree
	byID   map[int64]*Template
	counts map[int64]int // templates per source
	nextID int64
	dirty  map[int64]struct{}
}

// NewMiner creates a miner seeded with previously persisted templates.
func NewMiner(cfg Config, existing []Template, nextID int64) *Miner {
	cfg.defaults()
	m := &Miner{
		cfg:    cfg,
		roots:  map[rootKey]map[int]*node{},
		byID:   map[int64]*Template{},
		counts: map[int64]int{},
		nextID: nextID,
		dirty:  map[int64]struct{}{},
	}
	for i := range existing {
		t := existing[i]
		t.Tokens = append([]string(nil), t.Tokens...)
		m.insert(&t)
		if t.ID >= m.nextID {
			m.nextID = t.ID + 1
		}
	}
	if m.nextID < 1 {
		m.nextID = 1
	}
	return m
}

// Input chooses the text a template is mined from: the msg/message field of structured lines
// (so JSON keys and values don't fragment templates), otherwise the ANSI-stripped line.
func Input(e *model.Entry) string {
	if e.Fields != nil {
		for _, k := range []string{"msg", "message", "@m", "event"} {
			if v, ok := e.Fields[k]; ok && v != "" {
				return v
			}
		}
	}
	if e.Plain != "" {
		return e.Plain
	}
	return e.Message
}

// Assign finds or creates the template for a line and returns it and whether it is new.
func (m *Miner) Assign(sourceID int64, line string, level model.Level, ts time.Time) (*Template, bool) {
	tokens := Tokenize(line)
	if len(tokens) == 0 {
		tokens = []string{"<empty>"}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	leaf := m.leaf(rootKey{sourceID, level}, tokens)
	best, sim := m.bestMatch(leaf.clusters, tokens)
	full := m.counts[sourceID] >= m.cfg.MaxPerSource
	if best != nil && (sim >= m.cfg.SimThreshold || full) {
		m.merge(best, tokens)
		m.touch(best, level, ts)
		return best, false
	}
	if full {
		if t := m.closestAnywhere(sourceID, tokens); t != nil {
			m.touch(t, level, ts)
			return t, false
		}
	}
	t := &Template{ID: m.nextID, SourceID: sourceID, Tokens: tokens, Level: level, FirstSeen: ts, LastSeen: ts, Count: 0}
	if len(line) > 300 {
		line = line[:300]
	}
	t.Example = line
	m.nextID++
	leaf.clusters = append(leaf.clusters, t)
	m.byID[t.ID] = t
	m.counts[sourceID]++
	m.touch(t, level, ts)
	return t, true
}

func (m *Miner) touch(t *Template, level model.Level, ts time.Time) {
	t.Count++
	if ts.After(t.LastSeen) {
		t.LastSeen = ts
	}
	if ts.Before(t.FirstSeen) || t.FirstSeen.IsZero() {
		t.FirstSeen = ts
	}
	m.dirty[t.ID] = struct{}{}
}

// insert places a persisted template into the tree.
func (m *Miner) insert(t *Template) {
	leaf := m.leaf(rootKey{t.SourceID, t.Level}, t.Tokens)
	leaf.clusters = append(leaf.clusters, t)
	m.byID[t.ID] = t
	m.counts[t.SourceID]++
}

// leaf walks (and optionally builds) the prefix tree: token count, then the first
// Depth-2 tokens, with variable-looking tokens routed to a wildcard child.
func (m *Miner) leaf(key rootKey, tokens []string) *node {
	byLen := m.roots[key]
	if byLen == nil {
		byLen = map[int]*node{}
		m.roots[key] = byLen
	}
	n := byLen[len(tokens)]
	if n == nil {
		n = newNode()
		byLen[len(tokens)] = n
	}
	for d := 0; d < m.cfg.Depth-2 && d < len(tokens); d++ {
		key := tokens[d]
		if IsVariable(key) || hasDigit(key) {
			key = TokAny
		}
		child := n.children[key]
		if child == nil {
			if len(n.children) >= m.cfg.MaxChildren {
				key = TokAny
				child = n.children[key]
			}
			if child == nil {
				child = newNode()
				n.children[key] = child
			}
		}
		n = child
	}
	return n
}

// similarity is the share of positions where the template token equals the line token;
// template wildcards count as matches only when the line token is also variable.
func similarity(tmpl, tokens []string) (float64, int) {
	if len(tmpl) != len(tokens) {
		return 0, 0
	}
	same, params := 0, 0
	for i := range tmpl {
		switch {
		case tmpl[i] == TokAny:
			params++
		case tmpl[i] == tokens[i]:
			same++
		}
	}
	return float64(same) / float64(len(tmpl)), params
}

func (m *Miner) bestMatch(clusters []*Template, tokens []string) (*Template, float64) {
	var best *Template
	bestSim, bestParams := -1.0, -1
	for _, c := range clusters {
		sim, params := similarity(c.Tokens, tokens)
		if sim > bestSim || (sim == bestSim && params > bestParams) {
			best, bestSim, bestParams = c, sim, params
		}
	}
	return best, bestSim
}

func (m *Miner) closestAnywhere(sourceID int64, tokens []string) *Template {
	var best *Template
	bestSim := -1.0
	for _, t := range m.byID {
		if t.SourceID != sourceID {
			continue
		}
		sim, _ := similarity(t.Tokens, tokens)
		if sim > bestSim {
			best, bestSim = t, sim
		}
	}
	return best
}

// merge generalises the template at positions where the line differs.
func (m *Miner) merge(t *Template, tokens []string) {
	for i := range t.Tokens {
		a, b := t.Tokens[i], tokens[i]
		if a == b || a == TokAny {
			continue
		}
		// keep the key of differing key=value tokens: "key=<*>"
		if ka, _, ok := strings.Cut(a, "="); ok && ka != "" {
			if kb, _, ok := strings.Cut(b, "="); ok && ka == kb {
				t.Tokens[i] = ka + "=" + TokAny
				continue
			}
		}
		t.Tokens[i] = TokAny
	}
}

// Get returns a copy of a template.
func (m *Miner) Get(id int64) (Template, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.byID[id]
	if !ok {
		return Template{}, false
	}
	c := *t
	c.Tokens = append([]string(nil), t.Tokens...)
	return c, true
}

// All returns copies of every template.
func (m *Miner) All() []Template {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Template, 0, len(m.byID))
	for _, t := range m.byID {
		c := *t
		c.Tokens = append([]string(nil), t.Tokens...)
		out = append(out, c)
	}
	return out
}

// TakeDirty returns copies of templates changed since the last call, for persistence.
func (m *Miner) TakeDirty() []Template {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Template, 0, len(m.dirty))
	for id := range m.dirty {
		t := m.byID[id]
		c := *t
		c.Tokens = append([]string(nil), t.Tokens...)
		out = append(out, c)
	}
	m.dirty = map[int64]struct{}{}
	return out
}
