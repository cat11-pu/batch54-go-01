package task

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-b-01"
)

func TestFingerprintRejectsEmptyDocument(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	docs := [][]byte{nil, []byte("   \n\t"), []byte("# only a comment\n")}
	for _, doc := range docs {
		if _, err := g.Fingerprint(doc); !errors.Is(err, impl.ErrEmptyDocument) {
			t.Fatalf("doc %q: want ErrEmptyDocument, got %v", string(doc), err)
		}
	}
}

func TestFingerprintRejectsMalformedDocument(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	docs := []string{
		"query { user(id: 1 }",
		"query { user(id 1) { name } }",
		"query { user(id: \"1) { name } }",
	}
	for _, doc := range docs {
		if _, err := g.Fingerprint([]byte(doc)); !errors.Is(err, impl.ErrMalformedDocument) {
			t.Fatalf("doc %q: want ErrMalformedDocument, got %v", doc, err)
		}
	}
}

func TestFingerprintStableAndCountsCache(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	doc := []byte("query { user(id: 1) { name } }")
	first, err := g.Fingerprint(doc)
	if err != nil {
		t.Fatalf("first fingerprint: %v", err)
	}
	if first == "" {
		t.Fatal("first fingerprint is empty")
	}
	second, err := g.Fingerprint(doc)
	if err != nil {
		t.Fatalf("second fingerprint: %v", err)
	}
	if second != first {
		t.Fatalf("second fingerprint %q differs from first %q", second, first)
	}
	snap := g.Stats()
	if snap.Operations != 1 || snap.CacheHits != 1 {
		t.Fatalf("stats = %+v, want Operations=1 CacheHits=1", snap)
	}
}

func TestFingerprintIgnoresWhitespaceAndComments(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	a := []byte("query{user(id:1){name}}")
	b := []byte("query {\n  # profile card\n  user(id: 1) {\n    name\n  }\n}\n")
	fa, err := g.Fingerprint(a)
	if err != nil {
		t.Fatalf("fingerprint a: %v", err)
	}
	fb, err := g.Fingerprint(b)
	if err != nil {
		t.Fatalf("fingerprint b: %v", err)
	}
	if fa != fb {
		t.Fatalf("whitespace and comments changed fingerprint: %q vs %q", fa, fb)
	}
}

func TestFingerprintIgnoresVariableNames(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	a := []byte("query($id: ID!) { user(id: $id) { name } }")
	b := []byte("query($key: ID!) { user(id: $key) { name } }")
	fa, err := g.Fingerprint(a)
	if err != nil {
		t.Fatalf("fingerprint a: %v", err)
	}
	fb, err := g.Fingerprint(b)
	if err != nil {
		t.Fatalf("fingerprint b: %v", err)
	}
	if fa != fb {
		t.Fatalf("variable name changed fingerprint: %q vs %q", fa, fb)
	}
}

func TestNormalizeFlattensNestedSelections(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	canons := g.Normalize([]impl.Selection{
		{
			Name: "user",
			Args: []impl.Arg{{Name: "id", Value: "1"}},
			Selections: []impl.Selection{
				{Name: "name"},
			},
		},
	})
	if len(canons) != 2 {
		t.Fatalf("want 2 canonical paths, got %d: %+v", len(canons), canons)
	}
	if canons[0].Path != "user(id=1)" || canons[0].Field != "user" {
		t.Fatalf("canon[0] = %+v, want path user(id=1)", canons[0])
	}
	if got := strings.Join(canons[0].Args, ","); got != "id=1" {
		t.Fatalf("canon[0] args = %q, want id=1", got)
	}
	if canons[1].Path != "user(id=1).name" || canons[1].Field != "name" {
		t.Fatalf("canon[1] = %+v, want path user(id=1).name", canons[1])
	}
}

func TestNormalizeSortsArgsAndMasksVariableNames(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	canons := g.Normalize([]impl.Selection{
		{
			Name: "search",
			Args: []impl.Arg{
				{Name: "term", Value: "$phrase"},
				{Name: "limit", Value: "20"},
			},
		},
	})
	if len(canons) != 1 {
		t.Fatalf("want 1 canonical path, got %d: %+v", len(canons), canons)
	}
	if canons[0].Path != "search(limit=20,term=$)" {
		t.Fatalf("path = %q, want search(limit=20,term=$)", canons[0].Path)
	}
	if got := strings.Join(canons[0].Args, ","); got != "limit=20,term=$" {
		t.Fatalf("args = %q, want limit=20,term=$", got)
	}
}

func TestAllowedUsesAllowlistSnapshot(t *testing.T) {
	g := impl.NewGuard(impl.Policy{Allowlist: []impl.OpFingerprint{impl.OpFingerprint("fp-a")}})
	if got := g.Allowed(impl.OpFingerprint("fp-a")); got != impl.VerdictAllow {
		t.Fatalf("Allowed(fp-a) = %v, want VerdictAllow", got)
	}
	if got := g.Allowed(impl.OpFingerprint("fp-b")); got != impl.VerdictDeny {
		t.Fatalf("Allowed(fp-b) = %v, want VerdictDeny", got)
	}
}

func TestReplaceAllowlistSwapsSnapshot(t *testing.T) {
	g := impl.NewGuard(impl.Policy{Allowlist: []impl.OpFingerprint{impl.OpFingerprint("fp-a")}})
	if err := g.ReplaceAllowlist([]impl.OpFingerprint{impl.OpFingerprint("fp-b")}); err != nil {
		t.Fatalf("ReplaceAllowlist: %v", err)
	}
	if got := g.Allowed(impl.OpFingerprint("fp-a")); got != impl.VerdictDeny {
		t.Fatalf("Allowed(fp-a) after swap = %v, want VerdictDeny", got)
	}
	if got := g.Allowed(impl.OpFingerprint("fp-b")); got != impl.VerdictAllow {
		t.Fatalf("Allowed(fp-b) after swap = %v, want VerdictAllow", got)
	}
	list := g.Allowlist()
	if len(list) != 1 || list[0] != impl.OpFingerprint("fp-b") {
		t.Fatalf("Allowlist() = %v, want [fp-b]", list)
	}
}

func TestExplainReturnsCanonicalPaths(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	fp, err := g.Fingerprint([]byte("query { user(id: 1) { name } }"))
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	want := []string{"user(id=1)", "user(id=1).name"}
	got := g.Explain(fp)
	if len(got) != len(want) {
		t.Fatalf("Explain(%q) = %v, want %v", fp, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Explain(%q)[%d] = %q, want %q", fp, i, got[i], want[i])
		}
	}
	if unknown := g.Explain(impl.OpFingerprint("fp-unknown")); len(unknown) != 0 {
		t.Fatalf("Explain(unknown) = %v, want empty", unknown)
	}
}

func TestRecordDriftIdempotentForSameValues(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	fp := impl.OpFingerprint("fp-drift")
	drifted, err := g.RecordDrift(fp, map[string]any{"id": 1})
	if err != nil {
		t.Fatalf("first RecordDrift: %v", err)
	}
	if drifted {
		t.Fatal("first RecordDrift reported drift, want false")
	}
	drifted, err = g.RecordDrift(fp, map[string]any{"id": 1})
	if err != nil {
		t.Fatalf("second RecordDrift: %v", err)
	}
	if drifted {
		t.Fatal("repeated identical values reported drift, want false")
	}
	if n := g.DriftCount(fp); n != 1 {
		t.Fatalf("DriftCount = %d, want 1", n)
	}
}

func TestRecordDriftCountsPerFingerprint(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	fpA := impl.OpFingerprint("fp-a")
	fpB := impl.OpFingerprint("fp-b")
	for _, fp := range []impl.OpFingerprint{fpA, fpB} {
		drifted, err := g.RecordDrift(fp, map[string]any{"id": 1})
		if err != nil {
			t.Fatalf("RecordDrift(%q): %v", fp, err)
		}
		if drifted {
			t.Fatalf("first RecordDrift(%q) reported drift, want false", fp)
		}
	}
	if n := g.DriftCount(fpA); n != 1 {
		t.Fatalf("DriftCount(fp-a) = %d, want 1", n)
	}
	if n := g.DriftCount(fpB); n != 1 {
		t.Fatalf("DriftCount(fp-b) = %d, want 1", n)
	}
}

func TestRecordDriftRejectsAllowlistedFingerprint(t *testing.T) {
	fp := impl.OpFingerprint("fp-allow")
	g := impl.NewGuard(impl.Policy{Allowlist: []impl.OpFingerprint{fp}})
	if _, err := g.RecordDrift(fp, map[string]any{"id": 2}); !errors.Is(err, impl.ErrAllowlistedOperation) {
		t.Fatalf("want ErrAllowlistedOperation, got %v", err)
	}
	if n := g.DriftCount(fp); n != 0 {
		t.Fatalf("DriftCount = %d, want 0", n)
	}
}

func TestFingerprintConcurrentConsistent(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	doc := []byte("query { user(id: 7) { name } }")
	const workers = 8
	const rounds = 20
	results := make([][]impl.OpFingerprint, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			out := make([]impl.OpFingerprint, 0, rounds)
			for i := 0; i < rounds; i++ {
				fp, err := g.Fingerprint(doc)
				if err != nil {
					errs[idx] = err
					return
				}
				out = append(out, fp)
			}
			results[idx] = out
		}(w)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d: %v", i, err)
		}
	}
	for i, out := range results {
		if len(out) != rounds {
			t.Fatalf("worker %d produced %d fingerprints, want %d", i, len(out), rounds)
		}
		for _, fp := range out {
			if fp == "" || fp != out[0] {
				t.Fatalf("worker %d inconsistent fingerprints: %q vs %q", i, fp, out[0])
			}
		}
	}
	if snap := g.Stats(); snap.Operations != 1 {
		t.Fatalf("Operations = %d, want 1", snap.Operations)
	}
}

func TestFingerprintCacheBoundedByCapacity(t *testing.T) {
	g := impl.NewGuard(impl.Policy{})
	const total = 4097
	for i := 0; i < total; i++ {
		doc := []byte(fmt.Sprintf("query { f%d }", i))
		if _, err := g.Fingerprint(doc); err != nil {
			t.Fatalf("fingerprint %d: %v", i, err)
		}
	}
	snap := g.Stats()
	if snap.CacheSize != 4096 {
		t.Fatalf("CacheSize = %d, want 4096", snap.CacheSize)
	}
	if snap.Operations != total {
		t.Fatalf("Operations = %d, want %d", snap.Operations, total)
	}
}
