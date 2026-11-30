package task

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-b-13"
)

func newEscaper(t *testing.T) *impl.FilterEscape {
	t.Helper()
	f := impl.NewFilterEscape([]string{"uid", "cn", "mail"})
	if f == nil {
		t.Fatalf("NewFilterEscape returned nil")
	}
	return f
}

func TestNewFilterEscapeSortedAttrs(t *testing.T) {
	f := newEscaper(t)
	got := f.Attrs()
	want := []string{"cn", "mail", "uid"}
	if len(got) != len(want) {
		t.Fatalf("Attrs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Attrs = %v, want %v", got, want)
		}
	}
	got[0] = "mutated"
	if again := f.Attrs(); again[0] != "cn" {
		t.Fatalf("whitelist mutated through returned slice: %v", again)
	}
}

func TestEscapeFilterPlainValues(t *testing.T) {
	f := newEscaper(t)
	if got := f.EscapeFilter("alice"); got != "alice" {
		t.Fatalf("EscapeFilter(alice) = %q", got)
	}
	if got := f.EscapeFilter(""); got != "" {
		t.Fatalf("EscapeFilter(empty) = %q", got)
	}
}

func TestEscapeDNPlainValues(t *testing.T) {
	f := newEscaper(t)
	if got := f.EscapeDN("alice"); got != "alice" {
		t.Fatalf("EscapeDN(alice) = %q", got)
	}
	if got := f.EscapeDN("张三"); got != "张三" {
		t.Fatalf("EscapeDN(张三) = %q", got)
	}
	if got := f.EscapeDN(""); got != "" {
		t.Fatalf("EscapeDN(empty) = %q", got)
	}
}

func TestBuildRejectsUnknownAttr(t *testing.T) {
	f := newEscaper(t)
	if _, err := f.Build("cnx", "=", "v"); !errors.Is(err, impl.ErrBadAttr) {
		t.Fatalf("Build err = %v, want ErrBadAttr", err)
	}
}

func TestBuildRejectsBadOp(t *testing.T) {
	f := newEscaper(t)
	if _, err := f.Build("cn", "==", "v"); !errors.Is(err, impl.ErrBadOp) {
		t.Fatalf("Build err = %v, want ErrBadOp", err)
	}
}

func TestBuildRejectsNonStringValue(t *testing.T) {
	f := newEscaper(t)
	if _, err := f.Build("cn", "=", 42); !errors.Is(err, impl.ErrBadValue) {
		t.Fatalf("Build err = %v, want ErrBadValue", err)
	}
}

func TestBuildRejectsOverlongValue(t *testing.T) {
	f := newEscaper(t)
	if _, err := f.Build("cn", "=", strings.Repeat("a", 1025)); !errors.Is(err, impl.ErrValueTooLong) {
		t.Fatalf("Build err = %v, want ErrValueTooLong", err)
	}
}

func TestBuildSimpleFilterForm(t *testing.T) {
	f := newEscaper(t)
	filter, err := f.Build("cn", "=", "alice")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if filter.Kind != impl.KindSimple {
		t.Fatalf("Kind = %q, want simple", filter.Kind)
	}
	if filter.Value != "alice" {
		t.Fatalf("Value = %q, want alice", filter.Value)
	}
	if got := filter.Nodes(); got != 1 {
		t.Fatalf("Nodes = %d, want 1", got)
	}
	if got := filter.String(); got != "(cn=alice)" {
		t.Fatalf("String = %q, want (cn=alice)", got)
	}
}

func TestOrNodeCountAndString(t *testing.T) {
	a := impl.LdapFilter{Kind: impl.KindSimple, Attr: "cn", Op: "=", Value: "a"}
	b := impl.LdapFilter{Kind: impl.KindSimple, Attr: "cn", Op: "=", Value: "b"}
	combined, err := impl.Or(a, b)
	if err != nil {
		t.Fatalf("Or: %v", err)
	}
	if combined.Kind != impl.KindOr {
		t.Fatalf("Kind = %q, want or", combined.Kind)
	}
	if got := combined.Nodes(); got != 3 {
		t.Fatalf("Nodes = %d, want 3", got)
	}
	if got := combined.String(); got != "(|(cn=a)(cn=b))" {
		t.Fatalf("String = %q, want (|(cn=a)(cn=b))", got)
	}
}

func TestAndEnforcesNodeLimit(t *testing.T) {
	f := newEscaper(t)
	var filters []impl.LdapFilter
	for i := 0; i < 63; i++ {
		one, err := f.Build("cn", "=", "v"+strconv.Itoa(i))
		if err != nil {
			t.Fatalf("Build %d: %v", i, err)
		}
		filters = append(filters, one)
	}
	ok, err := impl.And(filters...)
	if err != nil {
		t.Fatalf("And(63): %v", err)
	}
	if got := ok.Nodes(); got != 64 {
		t.Fatalf("Nodes = %d, want 64", got)
	}
	filters = append(filters, filters[0])
	if _, err := impl.And(filters...); !errors.Is(err, impl.ErrNodeLimit) {
		t.Fatalf("And(64) err = %v, want ErrNodeLimit", err)
	}
}

func TestAndRejectsEmptyInput(t *testing.T) {
	if _, err := impl.And(); !errors.Is(err, impl.ErrBadFilter) {
		t.Fatalf("And() err = %v, want ErrBadFilter", err)
	}
}

func TestMatchInMemoryEquality(t *testing.T) {
	f := newEscaper(t)
	filter, err := f.Build("cn", "=", "alice")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	ok, err := f.MatchInMemory(filter, map[string][]string{"cn": {"alice"}})
	if err != nil {
		t.Fatalf("MatchInMemory: %v", err)
	}
	if !ok {
		t.Fatalf("alice should match cn=alice")
	}
	ok, err = f.MatchInMemory(filter, map[string][]string{"cn": {"bob"}})
	if err != nil {
		t.Fatalf("MatchInMemory: %v", err)
	}
	if ok {
		t.Fatalf("bob should not match cn=alice")
	}
}

func TestMatchInMemoryApproxIgnoresCase(t *testing.T) {
	f := newEscaper(t)
	loose, err := f.Build("cn", "~=", "ALICE")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	ok, err := f.MatchInMemory(loose, map[string][]string{"cn": {"alice"}})
	if err != nil {
		t.Fatalf("MatchInMemory: %v", err)
	}
	if !ok {
		t.Fatalf("~= must match case-insensitively")
	}
	strict, err := f.Build("cn", "=", "ALICE")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	ok, err = f.MatchInMemory(strict, map[string][]string{"cn": {"alice"}})
	if err != nil {
		t.Fatalf("MatchInMemory: %v", err)
	}
	if ok {
		t.Fatalf("= must be case-sensitive")
	}
}

func TestMatchInMemoryMultiValueAttr(t *testing.T) {
	f := newEscaper(t)
	filter, err := f.Build("mail", "=", "a@x.com")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	ok, err := f.MatchInMemory(filter, map[string][]string{"mail": {"b@x.com", "a@x.com"}})
	if err != nil {
		t.Fatalf("MatchInMemory: %v", err)
	}
	if !ok {
		t.Fatalf("multi-valued attribute should match on any value")
	}
}

func TestMatchInMemoryCompound(t *testing.T) {
	f := newEscaper(t)
	byCN, err := f.Build("cn", "=", "alice")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	byMail, err := f.Build("mail", "=", "a@x.com")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	attrs := map[string][]string{"mail": {"a@x.com"}}
	disj, err := impl.Or(byCN, byMail)
	if err != nil {
		t.Fatalf("Or: %v", err)
	}
	ok, err := f.MatchInMemory(disj, attrs)
	if err != nil {
		t.Fatalf("MatchInMemory: %v", err)
	}
	if !ok {
		t.Fatalf("Or should match when one branch matches")
	}
	conj, err := impl.And(byCN, byMail)
	if err != nil {
		t.Fatalf("And: %v", err)
	}
	ok, err = f.MatchInMemory(conj, attrs)
	if err != nil {
		t.Fatalf("MatchInMemory: %v", err)
	}
	if ok {
		t.Fatalf("And should not match when one branch misses")
	}
}
