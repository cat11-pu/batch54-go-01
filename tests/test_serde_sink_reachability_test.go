package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-b-11"
)

func hop(typ, method, signature string) impl.GadgetHop {
	return impl.GadgetHop{Type: typ, Method: method, Signature: signature}
}

func mustGraph(t *testing.T, entries []impl.Entry, gadgets []impl.Gadget, sinks []impl.Sink) *impl.Graph {
	t.Helper()
	g, err := impl.BuildGraph(entries, gadgets, sinks)
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	if g == nil {
		t.Fatalf("BuildGraph returned nil graph without error")
	}
	return g
}

func TestBuildGraphRejectsEntryWithoutType(t *testing.T) {
	g, err := impl.BuildGraph([]impl.Entry{{Hop: impl.GadgetHop{Method: "Read", Signature: "Read()"}}}, nil, nil)
	if !errors.Is(err, impl.ErrInvalidEntry) {
		t.Fatalf("want ErrInvalidEntry, got %v", err)
	}
	if g != nil {
		t.Fatalf("want nil graph on validation failure, got %v", g)
	}
}

func TestBuildGraphRejectsGadgetWithoutTarget(t *testing.T) {
	entries := []impl.Entry{{Hop: hop("A", "Call", "Call()")}}
	gadgets := []impl.Gadget{{From: hop("A", "Call", "Call()"), To: impl.GadgetHop{Type: "B"}}}
	sinks := []impl.Sink{{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}}
	g, err := impl.BuildGraph(entries, gadgets, sinks)
	if !errors.Is(err, impl.ErrInvalidGadget) {
		t.Fatalf("want ErrInvalidGadget, got %v", err)
	}
	if g != nil {
		t.Fatalf("want nil graph on validation failure, got %v", g)
	}
}

func TestBuildGraphRejectsSinkWithoutKind(t *testing.T) {
	entries := []impl.Entry{{Hop: hop("A", "Call", "Call()")}}
	gadgets := []impl.Gadget{{From: hop("A", "Call", "Call()"), To: hop("S", "Exec", "Exec()")}}
	sinks := []impl.Sink{{Hop: hop("S", "Exec", "Exec()")}}
	g, err := impl.BuildGraph(entries, gadgets, sinks)
	if !errors.Is(err, impl.ErrInvalidSink) {
		t.Fatalf("want ErrInvalidSink, got %v", err)
	}
	if g != nil {
		t.Fatalf("want nil graph on validation failure, got %v", g)
	}
}

func TestBuildGraphDedupesNodesAndEdges(t *testing.T) {
	entries := []impl.Entry{
		{Hop: hop("A", "Call", "Call()")},
		{Hop: hop("A", "Call", "Call()")},
	}
	gadgets := []impl.Gadget{
		{From: hop("A", "Call", "Call()"), To: hop("B", "Step", "Step()")},
		{From: hop("A", "Call", "Call()"), To: hop("B", "Step", "Step()")},
		{From: hop("B", "Step", "Step()"), To: hop("S", "Exec", "Exec()")},
	}
	sinks := []impl.Sink{
		{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"},
		{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"},
	}
	g := mustGraph(t, entries, gadgets, sinks)
	if got := g.NodeCount(); got != 3 {
		t.Fatalf("NodeCount = %d, want 3", got)
	}
	if got := g.EdgeCount(); got != 2 {
		t.Fatalf("EdgeCount = %d, want 2", got)
	}
}

func TestEntriesAndSinksReturnCopies(t *testing.T) {
	g := mustGraph(t,
		[]impl.Entry{{Hop: hop("A", "Call", "Call()")}},
		[]impl.Gadget{{From: hop("A", "Call", "Call()"), To: hop("S", "Exec", "Exec()")}},
		[]impl.Sink{{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}},
	)
	entries := g.Entries()
	if len(entries) != 1 {
		t.Fatalf("Entries len = %d, want 1", len(entries))
	}
	entries[0].Hop.Type = "mutated"
	if got := g.Entries()[0].Hop.Type; got != "A" {
		t.Fatalf("graph entry mutated through returned slice: %q", got)
	}
	sinks := g.Sinks()
	if len(sinks) != 1 {
		t.Fatalf("Sinks len = %d, want 1", len(sinks))
	}
	sinks[0].Kind = "mutated"
	if got := g.Sinks()[0].Kind; got != "exec" {
		t.Fatalf("graph sink mutated through returned slice: %q", got)
	}
}

func TestFindChainsRejectsInvalidDepth(t *testing.T) {
	g := mustGraph(t,
		[]impl.Entry{{Hop: hop("A", "Call", "Call()")}},
		[]impl.Gadget{{From: hop("A", "Call", "Call()"), To: hop("S", "Exec", "Exec()")}},
		[]impl.Sink{{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}},
	)
	for _, depth := range []int{0, -1} {
		chains, err := g.FindChains(depth)
		if !errors.Is(err, impl.ErrInvalidDepth) {
			t.Fatalf("FindChains(%d) err = %v, want ErrInvalidDepth", depth, err)
		}
		if len(chains) != 0 {
			t.Fatalf("FindChains(%d) returned %d chains, want 0", depth, len(chains))
		}
	}
}

func TestFindChainsSingleEdge(t *testing.T) {
	g := mustGraph(t,
		[]impl.Entry{{Hop: hop("A", "Call", "Call()")}},
		[]impl.Gadget{{From: hop("A", "Call", "Call()"), To: hop("S", "Exec", "Exec()")}},
		[]impl.Sink{{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}},
	)
	chains, err := g.FindChains(3)
	if err != nil {
		t.Fatalf("FindChains: %v", err)
	}
	if len(chains) != 1 {
		t.Fatalf("got %d chains, want 1", len(chains))
	}
	c := chains[0]
	if c.Entry.Type != "A" || c.Entry.Method != "Call" {
		t.Fatalf("chain entry = %+v", c.Entry)
	}
	if len(c.Hops) != 2 {
		t.Fatalf("Hops len = %d, want 2", len(c.Hops))
	}
	if c.Hops[0] != c.Entry {
		t.Fatalf("Hops[0] = %+v, want entry %+v", c.Hops[0], c.Entry)
	}
	if c.Hops[1].Type != "S" || c.Hops[1].Method != "Exec" {
		t.Fatalf("Hops[1] = %+v", c.Hops[1])
	}
	if c.Sink.Kind != "exec" || c.Sink.Hop != c.Hops[1] {
		t.Fatalf("sink = %+v, want hop %+v", c.Sink, c.Hops[1])
	}
}

func TestFindChainsRespectsMaxDepth(t *testing.T) {
	g := mustGraph(t,
		[]impl.Entry{{Hop: hop("A", "Call", "Call()")}},
		[]impl.Gadget{
			{From: hop("A", "Call", "Call()"), To: hop("B", "Step", "Step()")},
			{From: hop("B", "Step", "Step()"), To: hop("S", "Exec", "Exec()")},
		},
		[]impl.Sink{{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}},
	)
	shallow, err := g.FindChains(1)
	if err != nil {
		t.Fatalf("FindChains(1): %v", err)
	}
	if len(shallow) != 0 {
		t.Fatalf("FindChains(1) = %d chains, want 0", len(shallow))
	}
	deep, err := g.FindChains(2)
	if err != nil {
		t.Fatalf("FindChains(2): %v", err)
	}
	if len(deep) != 1 {
		t.Fatalf("FindChains(2) = %d chains, want 1", len(deep))
	}
	if len(deep[0].Hops) != 3 {
		t.Fatalf("Hops len = %d, want 3", len(deep[0].Hops))
	}
}

func TestFindChainsSortedByLengthThenEntry(t *testing.T) {
	g := mustGraph(t,
		[]impl.Entry{
			{Hop: hop("C", "Wrap", "Wrap()")},
			{Hop: hop("A", "Handle", "Handle()")},
			{Hop: hop("B", "Prepare", "Prepare()")},
		},
		[]impl.Gadget{
			{From: hop("A", "Handle", "Handle()"), To: hop("S", "Exec", "Exec()")},
			{From: hop("B", "Prepare", "Prepare()"), To: hop("S", "Exec", "Exec()")},
			{From: hop("C", "Wrap", "Wrap()"), To: hop("D", "Load", "Load()")},
			{From: hop("D", "Load", "Load()"), To: hop("S", "Exec", "Exec()")},
		},
		[]impl.Sink{{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}},
	)
	chains, err := g.FindChains(4)
	if err != nil {
		t.Fatalf("FindChains: %v", err)
	}
	if len(chains) != 3 {
		t.Fatalf("got %d chains, want 3", len(chains))
	}
	gotOrder := []string{chains[0].Entry.Type, chains[1].Entry.Type, chains[2].Entry.Type}
	wantOrder := []string{"A", "B", "C"}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("chain order = %v, want %v", gotOrder, wantOrder)
		}
	}
	if len(chains[0].Hops) != 2 || len(chains[1].Hops) != 2 || len(chains[2].Hops) != 3 {
		t.Fatalf("hop lengths = %d,%d,%d, want 2,2,3",
			len(chains[0].Hops), len(chains[1].Hops), len(chains[2].Hops))
	}
}

func TestFindChainsEmptyWhenSinkUnreachable(t *testing.T) {
	g := mustGraph(t,
		[]impl.Entry{{Hop: hop("A", "Handle", "Handle()")}},
		[]impl.Gadget{{From: hop("A", "Handle", "Handle()"), To: hop("B", "Step", "Step()")}},
		[]impl.Sink{{Hop: hop("T", "Exec", "Exec()"), Kind: "exec"}},
	)
	chains, err := g.FindChains(4)
	if err != nil {
		t.Fatalf("FindChains: %v", err)
	}
	if len(chains) != 0 {
		t.Fatalf("got %d chains, want 0", len(chains))
	}
}

func TestDedupKeepsShortestChain(t *testing.T) {
	entry := hop("A", "Call", "Call()")
	sink := impl.Sink{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}
	short := impl.Chain{Entry: entry, Hops: []impl.GadgetHop{entry, sink.Hop}, Sink: sink}
	long := impl.Chain{
		Entry: entry,
		Hops:  []impl.GadgetHop{entry, hop("B", "Step", "Step()"), sink.Hop},
		Sink:  sink,
	}
	out := impl.Dedup([]impl.Chain{long, short})
	if len(out) != 1 {
		t.Fatalf("Dedup returned %d chains, want 1", len(out))
	}
	if len(out[0].Hops) != 2 {
		t.Fatalf("kept chain has %d hops, want 2", len(out[0].Hops))
	}
}

func TestSeverityBySinkKind(t *testing.T) {
	cases := []struct {
		kind string
		want impl.Level
	}{
		{"exec", impl.LevelCritical},
		{"file_write", impl.LevelHigh},
		{"reflect_call", impl.LevelMedium},
		{"other", impl.LevelLow},
	}
	for _, tc := range cases {
		chain := impl.Chain{Sink: impl.Sink{Kind: tc.kind}}
		if got := impl.Severity(chain); got != tc.want {
			t.Fatalf("Severity(%q) = %v, want %v", tc.kind, got, tc.want)
		}
	}
}

func TestLevelString(t *testing.T) {
	cases := []struct {
		level impl.Level
		want  string
	}{
		{impl.LevelLow, "low"},
		{impl.LevelMedium, "medium"},
		{impl.LevelHigh, "high"},
		{impl.LevelCritical, "critical"},
		{impl.Level(42), "unknown"},
	}
	for _, tc := range cases {
		if got := tc.level.String(); got != tc.want {
			t.Fatalf("Level(%d).String() = %q, want %q", int(tc.level), got, tc.want)
		}
	}
}

func TestWitnessReturnsCopy(t *testing.T) {
	entry := hop("A", "Call", "Call()")
	sink := impl.Sink{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}
	chain := impl.Chain{
		Entry: entry,
		Hops:  []impl.GadgetHop{entry, hop("B", "Step", "Step()"), sink.Hop},
		Sink:  sink,
	}
	w := impl.Witness(chain)
	if len(w) != 3 {
		t.Fatalf("Witness len = %d, want 3", len(w))
	}
	if w[0] != entry {
		t.Fatalf("Witness[0] = %+v, want %+v", w[0], entry)
	}
	w[1].Method = "hacked"
	if chain.Hops[1].Method != "Step" {
		t.Fatalf("Witness leaked internal slice: chain hop = %q", chain.Hops[1].Method)
	}
}

func TestPartialFalseForSmallGraph(t *testing.T) {
	g := mustGraph(t,
		[]impl.Entry{{Hop: hop("A", "Call", "Call()")}},
		[]impl.Gadget{{From: hop("A", "Call", "Call()"), To: hop("S", "Exec", "Exec()")}},
		[]impl.Sink{{Hop: hop("S", "Exec", "Exec()"), Kind: "exec"}},
	)
	if g.Partial() {
		t.Fatalf("Partial() = true on a three-node graph")
	}
	if _, err := g.FindChains(3); err != nil {
		t.Fatalf("FindChains: %v", err)
	}
	if g.Partial() {
		t.Fatalf("Partial() = true after a two-node search")
	}
}
