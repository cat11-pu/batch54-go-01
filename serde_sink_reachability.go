package task

import (
	"errors"
	"sort"
	"sync/atomic"
)

var (
	// ErrInvalidEntry 入口缺少类型或方法。
	ErrInvalidEntry = errors.New("invalid entry")
	// ErrInvalidGadget 调用边缺少起点或终点。
	ErrInvalidGadget = errors.New("invalid gadget")
	// ErrInvalidSink 危险汇点缺少必要字段。
	ErrInvalidSink = errors.New("invalid sink")
	// ErrInvalidDepth 最大链深不是正整数。
	ErrInvalidDepth = errors.New("invalid max depth")
)

// Level 表示链抵达汇点后的风险等级。
type Level int

const (
	LevelLow Level = iota
	LevelMedium
	LevelHigh
	LevelCritical
)

// GadgetHop 是图上的一个节点：接收者类型、方法与方法签名。
type GadgetHop struct {
	Type      string
	Method    string
	Signature string
}

// Entry 是一个反序列化入口节点。
type Entry struct {
	Hop GadgetHop
}

// Gadget 是一条从 From 到 To 的调用边。
type Gadget struct {
	From GadgetHop
	To   GadgetHop
}

// Sink 是一个危险汇点，Kind 取 exec、file_write、reflect_call 等。
type Sink struct {
	Hop  GadgetHop
	Kind string
}

// Chain 是一条从入口抵达汇点的调用链。
type Chain struct {
	Entry GadgetHop
	Hops  []GadgetHop
	Sink  Sink
}

// Graph 是构建后不可变的类型方法图。
type Graph struct {
	entries []Entry
	gadgets []Gadget
	sinks   []Sink

	nodes     map[GadgetHop]struct{}
	adjacency map[GadgetHop][]GadgetHop
	sinkByHop map[GadgetHop]Sink
	partial   atomic.Bool
}

const (
	maxExpansionsPerEntry = 10000
	maxChainDepth         = 12
)

// BuildGraph 校验输入并构建不可变图。
func BuildGraph(entries []Entry, gadgets []Gadget, sinks []Sink) (*Graph, error) {
	for _, entry := range entries {
		if !validHop(entry.Hop) {
			return nil, ErrInvalidEntry
		}
	}
	for _, gadget := range gadgets {
		if !validHop(gadget.From) || !validHop(gadget.To) {
			return nil, ErrInvalidGadget
		}
	}
	for _, sink := range sinks {
		if !validHop(sink.Hop) || sink.Kind == "" {
			return nil, ErrInvalidSink
		}
	}

	dedupedEntries := make([]Entry, 0, len(entries))
	seenEntries := make(map[GadgetHop]struct{}, len(entries))
	for _, entry := range entries {
		if _, ok := seenEntries[entry.Hop]; ok {
			continue
		}
		seenEntries[entry.Hop] = struct{}{}
		dedupedEntries = append(dedupedEntries, entry)
	}

	dedupedGadgets := make([]Gadget, 0, len(gadgets))
	seenGadgets := make(map[[2]GadgetHop]struct{}, len(gadgets))
	for _, gadget := range gadgets {
		key := [2]GadgetHop{gadget.From, gadget.To}
		if _, ok := seenGadgets[key]; ok {
			continue
		}
		seenGadgets[key] = struct{}{}
		dedupedGadgets = append(dedupedGadgets, gadget)
	}

	dedupedSinks := make([]Sink, 0, len(sinks))
	seenSinks := make(map[GadgetHop]struct{}, len(sinks))
	for _, sink := range sinks {
		if _, ok := seenSinks[sink.Hop]; ok {
			continue
		}
		seenSinks[sink.Hop] = struct{}{}
		dedupedSinks = append(dedupedSinks, sink)
	}

	nodes := make(map[GadgetHop]struct{}, len(dedupedEntries)+2*len(dedupedGadgets)+len(dedupedSinks))
	adjacency := make(map[GadgetHop][]GadgetHop)
	addNode := func(hop GadgetHop) {
		nodes[hop] = struct{}{}
	}

	for _, entry := range dedupedEntries {
		addNode(entry.Hop)
	}
	for _, gadget := range dedupedGadgets {
		addNode(gadget.From)
		addNode(gadget.To)
		adjacency[gadget.From] = append(adjacency[gadget.From], gadget.To)
	}

	sinkByHop := make(map[GadgetHop]Sink, len(dedupedSinks))
	for _, sink := range dedupedSinks {
		addNode(sink.Hop)
		sinkByHop[sink.Hop] = sink
	}

	return &Graph{
		entries:   dedupedEntries,
		gadgets:   dedupedGadgets,
		sinks:     dedupedSinks,
		nodes:     nodes,
		adjacency: adjacency,
		sinkByHop: sinkByHop,
	}, nil
}

// FindChains 在给定最大链深内枚举入口到汇点的链。
func (g *Graph) FindChains(maxDepth int) ([]Chain, error) {
	if maxDepth <= 0 {
		g.partial.Store(false)
		return []Chain{}, ErrInvalidDepth
	}

	g.partial.Store(false)

	depthLimit := maxDepth
	hardCapped := false
	if depthLimit > maxChainDepth {
		depthLimit = maxChainDepth
		hardCapped = true
	}

	chains := make([]Chain, 0)
	partial := false
	for _, entry := range g.entries {
		entryChains, entryPartial := g.findFromEntry(entry.Hop, maxDepth, depthLimit, hardCapped)
		chains = append(chains, entryChains...)
		if entryPartial {
			partial = true
		}
	}

	sortChains(chains)
	g.partial.Store(partial)
	return chains, nil
}

type searchState struct {
	hops []GadgetHop
}

func (g *Graph) findFromEntry(entry GadgetHop, maxDepth, depthLimit int, hardCapped bool) ([]Chain, bool) {
	chains := make([]Chain, 0)
	queue := []searchState{{hops: []GadgetHop{entry}}}
	head := 0
	expansions := 0
	partial := false

	for head < len(queue) {
		state := queue[head]
		head++

		depth := len(state.hops) - 1
		current := state.hops[depth]

		if depth >= depthLimit {
			if hardCapped {
				for _, next := range g.adjacency[current] {
					if !containsHop(state.hops, next) {
						partial = true
						break
					}
				}
			}
			continue
		}

		budgetExhausted := false

		for _, next := range g.adjacency[current] {
			if containsHop(state.hops, next) {
				continue
			}
			sink, ok := g.sinkByHop[next]
			if !ok {
				continue
			}
			if expansions >= maxExpansionsPerEntry {
				partial = true
				budgetExhausted = true
				break
			}
			expansions++
			hops := appendHop(state.hops, next)
			chains = append(chains, Chain{Entry: entry, Hops: hops, Sink: sink})
		}
		if budgetExhausted {
			break
		}

		for _, next := range g.adjacency[current] {
			if containsHop(state.hops, next) {
				continue
			}
			if _, ok := g.sinkByHop[next]; ok {
				continue
			}
			if expansions >= maxExpansionsPerEntry {
				partial = true
				budgetExhausted = true
				break
			}
			expansions++

			nextDepth := depth + 1
			if nextDepth > depthLimit {
				continue
			}
			if nextDepth == depthLimit && !hardCapped {
				// Even a sink below this node would exceed the requested depth.
				continue
			}
			queue = append(queue, searchState{hops: appendHop(state.hops, next)})
		}
		if budgetExhausted {
			break
		}
	}

	return chains, partial
}

// Partial 报告最近一次枚举是否因预算截断。
func (g *Graph) Partial() bool { return g.partial.Load() }

// NodeCount 返回去重后的节点数。
func (g *Graph) NodeCount() int { return len(g.nodes) }

// EdgeCount 返回去重后的边数。
func (g *Graph) EdgeCount() int { return len(g.gadgets) }

// Entries 返回入口的副本。
func (g *Graph) Entries() []Entry {
	return append([]Entry(nil), g.entries...)
}

// Sinks 返回汇点的副本。
func (g *Graph) Sinks() []Sink {
	return append([]Sink(nil), g.sinks...)
}

// Witness 返回一条链的最小跳序列副本。
func Witness(chain Chain) []GadgetHop {
	return append([]GadgetHop(nil), chain.Hops...)
}

// Severity 按汇点类别给出风险等级。
func Severity(chain Chain) Level {
	switch chain.Sink.Kind {
	case "exec":
		return LevelCritical
	case "file_write":
		return LevelHigh
	case "reflect_call":
		return LevelMedium
	default:
		return LevelLow
	}
}

// Dedup 按入口与汇点去重，保留最短链。
func Dedup(chains []Chain) []Chain {
	type chainKey struct {
		entry GadgetHop
		sink  GadgetHop
		kind  string
	}

	out := make([]Chain, 0, len(chains))
	positions := make(map[chainKey]int, len(chains))
	for _, chain := range chains {
		key := chainKey{entry: chain.Entry, sink: chain.Sink.Hop, kind: chain.Sink.Kind}
		idx, ok := positions[key]
		if !ok {
			positions[key] = len(out)
			out = append(out, cloneChain(chain))
			continue
		}
		if edgeCount(chain) < edgeCount(out[idx]) {
			out[idx] = cloneChain(chain)
		}
	}
	return out
}

// String 返回等级的文本形式。
func (l Level) String() string {
	switch l {
	case LevelLow:
		return "low"
	case LevelMedium:
		return "medium"
	case LevelHigh:
		return "high"
	case LevelCritical:
		return "critical"
	default:
		return "unknown"
	}
}

func validHop(hop GadgetHop) bool {
	return hop.Type != "" && hop.Method != ""
}

func appendHop(hops []GadgetHop, next GadgetHop) []GadgetHop {
	out := make([]GadgetHop, len(hops)+1)
	copy(out, hops)
	out[len(hops)] = next
	return out
}

func containsHop(hops []GadgetHop, hop GadgetHop) bool {
	for _, existing := range hops {
		if existing == hop {
			return true
		}
	}
	return false
}

func edgeCount(chain Chain) int {
	if len(chain.Hops) == 0 {
		return 0
	}
	return len(chain.Hops) - 1
}

func cloneChain(chain Chain) Chain {
	return Chain{
		Entry: chain.Entry,
		Hops:  append([]GadgetHop(nil), chain.Hops...),
		Sink:  chain.Sink,
	}
}

func sortChains(chains []Chain) {
	sort.Slice(chains, func(i, j int) bool {
		left, right := chains[i], chains[j]
		leftEdges, rightEdges := edgeCount(left), edgeCount(right)
		if leftEdges != rightEdges {
			return leftEdges < rightEdges
		}
		if cmp := compareHop(left.Entry, right.Entry); cmp != 0 {
			return cmp < 0
		}
		return compareHops(left.Hops, right.Hops) < 0
	})
}

func compareHop(a, b GadgetHop) int {
	if a.Type != b.Type {
		if a.Type < b.Type {
			return -1
		}
		return 1
	}
	if a.Method != b.Method {
		if a.Method < b.Method {
			return -1
		}
		return 1
	}
	if a.Signature != b.Signature {
		if a.Signature < b.Signature {
			return -1
		}
		return 1
	}
	return 0
}

func compareHops(a, b []GadgetHop) int {
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	for i := 0; i < limit; i++ {
		if cmp := compareHop(a[i], b[i]); cmp != 0 {
			return cmp
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	default:
		return 0
	}
}
