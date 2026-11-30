package task

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-b-10"
)

func TestResolveQueryValueIntoView(t *testing.T) {
	r := impl.NewResolver()
	specs := impl.ParamSpecs{{Key: "page", Sources: []impl.Source{impl.SourceQuery}}}
	v, err := r.Resolve(impl.Parts{Query: "page=2"}, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	got, ok := v.Get("page")
	if !ok || got != "2" {
		t.Fatalf("get page = %q ok=%v", got, ok)
	}
	if v.Len() != 1 {
		t.Fatalf("len = %d, want 1", v.Len())
	}
}

func TestResolveIgnoresUnspecifiedKeys(t *testing.T) {
	r := impl.NewResolver()
	specs := impl.ParamSpecs{{Key: "page", Sources: []impl.Source{impl.SourceQuery}}}
	v, err := r.Resolve(impl.Parts{Query: "page=2&utm=x&debug=1"}, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	keys := v.Keys()
	if len(keys) != 1 || keys[0] != "page" {
		t.Fatalf("keys = %v, want [page]", keys)
	}
	if _, ok := v.Get("utm"); ok {
		t.Fatalf("utm must not appear in the view")
	}
}

func TestSpecSourceOrderWins(t *testing.T) {
	parts := impl.Parts{
		Header: map[string][]string{"page": {"1"}},
		Cookie: map[string][]string{"page": {"2"}},
	}
	headerFirst := impl.ParamSpecs{{Key: "page", Sources: []impl.Source{impl.SourceHeader, impl.SourceCookie}}}
	v, err := impl.NewResolver().Resolve(parts, headerFirst)
	if err != nil {
		t.Fatalf("resolve header first: %v", err)
	}
	if got, _ := v.Get("page"); got != "1" {
		t.Fatalf("header first = %q, want 1", got)
	}
	cookieFirst := impl.ParamSpecs{{Key: "page", Sources: []impl.Source{impl.SourceCookie, impl.SourceHeader}}}
	v, err = impl.NewResolver().Resolve(parts, cookieFirst)
	if err != nil {
		t.Fatalf("resolve cookie first: %v", err)
	}
	if got, _ := v.Get("page"); got != "2" {
		t.Fatalf("cookie first = %q, want 2", got)
	}
}

func TestDefaultRankPicksQuery(t *testing.T) {
	specs := impl.ParamSpecs{{Key: "page"}}
	parts := impl.Parts{Query: "page=1", Cookie: map[string][]string{"page": {"2"}}}
	v, err := impl.NewResolver().Resolve(parts, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got, _ := v.Get("page"); got != "1" {
		t.Fatalf("default rank = %q, want 1", got)
	}
}

func TestAllReturnsValuesInOrder(t *testing.T) {
	specs := impl.ParamSpecs{{Key: "tag", Sources: []impl.Source{impl.SourceQuery}}}
	v, err := impl.NewResolver().Resolve(impl.Parts{Query: "tag=go&tag=web"}, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	vals := v.All("tag")
	if len(vals) != 2 || vals[0] != "go" || vals[1] != "web" {
		t.Fatalf("all tag = %v", vals)
	}
}

func TestDuplicateListsOccurrences(t *testing.T) {
	specs := impl.ParamSpecs{{Key: "tag", Sources: []impl.Source{impl.SourceQuery}}}
	v, err := impl.NewResolver().Resolve(impl.Parts{Query: "tag=go&tag=web"}, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	occ, err := v.Duplicate("tag")
	if err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	if len(occ) != 2 {
		t.Fatalf("occurrences = %v", occ)
	}
	if occ[0].Value != "go" || occ[0].Source != impl.SourceQuery || occ[0].Index != 0 {
		t.Fatalf("occ[0] = %+v", occ[0])
	}
	if occ[1].Value != "web" || occ[1].Index != 1 {
		t.Fatalf("occ[1] = %+v", occ[1])
	}
}

func TestExplainReportsWinningSource(t *testing.T) {
	specs := impl.ParamSpecs{{Key: "page", Sources: []impl.Source{impl.SourceQuery, impl.SourceForm}}}
	v, err := impl.NewResolver().Resolve(impl.Parts{Body: "page=7"}, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	tr := v.Explain("page")
	if tr.Key != "page" || tr.Source != impl.SourceForm || tr.Rank != 1 {
		t.Fatalf("trace = %+v", tr)
	}
	if len(tr.Values) != 1 || tr.Values[0] != "7" {
		t.Fatalf("trace values = %v", tr.Values)
	}
}

func TestKeysSorted(t *testing.T) {
	specs := impl.ParamSpecs{
		{Key: "z", Sources: []impl.Source{impl.SourceQuery}},
		{Key: "a", Sources: []impl.Source{impl.SourceQuery}},
	}
	v, err := impl.NewResolver().Resolve(impl.Parts{Query: "z=2&a=1"}, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	keys := v.Keys()
	if len(keys) != 2 || keys[0] != "a" || keys[1] != "z" {
		t.Fatalf("keys = %v", keys)
	}
}

func TestDefaultRankOrder(t *testing.T) {
	r := impl.NewResolver()
	if got := r.Rank(impl.SourceQuery); got != 0 {
		t.Fatalf("query rank = %d, want 0", got)
	}
	if got := r.Rank(impl.SourceForm); got != 1 {
		t.Fatalf("form rank = %d, want 1", got)
	}
	if got := r.Rank(impl.SourceCookie); got != 2 {
		t.Fatalf("cookie rank = %d, want 2", got)
	}
	if got := r.Rank(impl.SourceHeader); got != 3 {
		t.Fatalf("header rank = %d, want 3", got)
	}
}

func TestWithSourceOrderChangesRank(t *testing.T) {
	r := impl.NewResolver(impl.WithSourceOrder(impl.SourceHeader, impl.SourceQuery))
	if got := r.Rank(impl.SourceHeader); got != 0 {
		t.Fatalf("header rank = %d, want 0", got)
	}
	if got := r.Rank(impl.SourceQuery); got != 1 {
		t.Fatalf("query rank = %d, want 1", got)
	}
}

func TestCaseFoldMatchesSpec(t *testing.T) {
	r := impl.NewResolver(impl.CaseFold(impl.CaseFoldLower))
	specs := impl.ParamSpecs{{Key: "page", Sources: []impl.Source{impl.SourceQuery}}}
	v, err := r.Resolve(impl.Parts{Query: "Page=2"}, specs)
	if err != nil {
		t.Fatalf("resolve folded: %v", err)
	}
	got, ok := v.Get("page")
	if !ok || got != "2" {
		t.Fatalf("get page = %q ok=%v", got, ok)
	}
	keys := v.Keys()
	if len(keys) != 1 || keys[0] != "page" {
		t.Fatalf("keys = %v, want [page]", keys)
	}
	if tr := v.Explain("page"); !tr.Folded {
		t.Fatalf("trace must report folded key: %+v", tr)
	}
}

func TestArrayLimitRejectsTooManyValues(t *testing.T) {
	r := impl.NewResolver(impl.WithArrayLimit(3))
	vals, err := r.NormalizeArray("a", []string{"1", "2", "3"})
	if err != nil {
		t.Fatalf("three values: %v", err)
	}
	if len(vals) != 3 || vals[0] != "1" || vals[2] != "3" {
		t.Fatalf("normalized = %v", vals)
	}
	if _, err := r.NormalizeArray("a", []string{"1", "2", "3", "4"}); !errors.Is(err, impl.ErrArrayTooLong) {
		t.Fatalf("want ErrArrayTooLong, got %v", err)
	}
}

func TestOccurrenceLimitRejectsNinthValue(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 9; i++ {
		if i > 0 {
			b.WriteString("&")
		}
		fmt.Fprintf(&b, "k=%d", i)
	}
	specs := impl.ParamSpecs{{Key: "k", Sources: []impl.Source{impl.SourceQuery}}}
	_, err := impl.NewResolver().Resolve(impl.Parts{Query: b.String()}, specs)
	if !errors.Is(err, impl.ErrTooManyOccurrences) {
		t.Fatalf("want ErrTooManyOccurrences, got %v", err)
	}
}

func TestProtectedSingleValueAccepted(t *testing.T) {
	specs := impl.ParamSpecs{{Key: "role", Sources: []impl.Source{impl.SourceQuery}, Protected: true}}
	v, err := impl.NewResolver().Resolve(impl.Parts{Query: "role=user"}, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	got, ok := v.Get("role")
	if !ok || got != "user" {
		t.Fatalf("role = %q ok=%v", got, ok)
	}
	if tr := v.Explain("role"); tr.Source != impl.SourceQuery {
		t.Fatalf("trace = %+v", tr)
	}
}

func TestHeaderAndCookieSources(t *testing.T) {
	specs := impl.ParamSpecs{
		{Key: "tenant", Sources: []impl.Source{impl.SourceHeader}},
		{Key: "sess", Sources: []impl.Source{impl.SourceCookie}},
	}
	parts := impl.Parts{
		Header: map[string][]string{"tenant": {"t1"}},
		Cookie: map[string][]string{"sess": {"s1"}},
	}
	v, err := impl.NewResolver().Resolve(parts, specs)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got, ok := v.Get("tenant"); !ok || got != "t1" {
		t.Fatalf("tenant = %q ok=%v", got, ok)
	}
	if got, ok := v.Get("sess"); !ok || got != "s1" {
		t.Fatalf("sess = %q ok=%v", got, ok)
	}
	if tr := v.Explain("sess"); tr.Source != impl.SourceCookie || tr.Rank != 2 {
		t.Fatalf("sess trace = %+v", tr)
	}
}
