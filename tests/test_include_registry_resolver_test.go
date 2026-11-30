package task

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-b-06"
)

func hexDigest() string {
	return strings.Repeat("a", 64)
}

func TestRegisterResolveReturnsPinnedTarget(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	want := impl.IncludeTarget{Logical: "views/home", Path: "/srv/pinned/views/home.html", Digest: hexDigest()}
	if err := r.Register("views/home", want); err != nil {
		t.Fatalf("register views/home: %v", err)
	}
	got, err := r.Resolve("views/home")
	if err != nil {
		t.Fatalf("resolve views/home: %v", err)
	}
	if got.Logical != "views/home" || got.Path != want.Path || got.Digest != want.Digest {
		t.Fatalf("target mismatch: %+v", got)
	}
}

func TestResolveAllKeepsRequestOrder(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	for _, n := range []string{"a/one", "b/two", "c/three"} {
		tgt := impl.IncludeTarget{Logical: n, Path: "/srv/pinned/" + n, Digest: hexDigest()}
		if err := r.Register(n, tgt); err != nil {
			t.Fatalf("register %s: %v", n, err)
		}
	}
	got, err := r.ResolveAll([]string{"c/three", "a/one", "b/two"})
	if err != nil {
		t.Fatalf("resolve all: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 targets, got %d", len(got))
	}
	if got[0].Logical != "c/three" || got[1].Logical != "a/one" || got[2].Logical != "b/two" {
		t.Fatalf("order mismatch: %q %q %q", got[0].Logical, got[1].Logical, got[2].Logical)
	}
}

func TestDuplicateRegisterRejected(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	first := impl.IncludeTarget{Logical: "views/home", Path: "/srv/pinned/v1.html", Digest: hexDigest()}
	if err := r.Register("views/home", first); err != nil {
		t.Fatalf("first register: %v", err)
	}
	second := impl.IncludeTarget{Logical: "views/home", Path: "/srv/pinned/v2.html", Digest: hexDigest()}
	if err := r.Register("views/home", second); !errors.Is(err, impl.ErrDuplicateLogical) {
		t.Fatalf("want ErrDuplicateLogical, got %v", err)
	}
	got, err := r.Resolve("views/home")
	if err != nil {
		t.Fatalf("resolve after duplicate: %v", err)
	}
	if got.Path != first.Path {
		t.Fatalf("first entry must win, got %q", got.Path)
	}
}

func TestSegmentLengthLimit(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	max := strings.Repeat("s", 128)
	if err := r.Register(max, impl.IncludeTarget{Logical: max, Path: "/srv/pinned/max.html", Digest: hexDigest()}); err != nil {
		t.Fatalf("128 byte segment must be accepted: %v", err)
	}
	long := strings.Repeat("t", 129)
	err := r.Register(long, impl.IncludeTarget{Logical: long, Path: "/srv/pinned/long.html", Digest: hexDigest()})
	if !errors.Is(err, impl.ErrSegmentTooLong) {
		t.Fatalf("want ErrSegmentTooLong, got %v", err)
	}
}

func TestDepthLimit(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	segs := make([]string, 0, 17)
	for i := 0; i < 16; i++ {
		segs = append(segs, fmt.Sprintf("s%d", i))
	}
	okName := strings.Join(segs, "/")
	if err := r.Register(okName, impl.IncludeTarget{Logical: okName, Path: "/srv/pinned/ok.html", Digest: hexDigest()}); err != nil {
		t.Fatalf("16 segment name must be accepted: %v", err)
	}
	segs = append(segs, "s16")
	deepName := strings.Join(segs, "/")
	err := r.Register(deepName, impl.IncludeTarget{Logical: deepName, Path: "/srv/pinned/deep.html", Digest: hexDigest()})
	if !errors.Is(err, impl.ErrTooDeep) {
		t.Fatalf("want ErrTooDeep, got %v", err)
	}
}

func TestSealBlocksRegistration(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	tgt := impl.IncludeTarget{Logical: "views/home", Path: "/srv/pinned/home.html", Digest: hexDigest()}
	if err := r.Register("views/home", tgt); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := r.Seal(); err != nil {
		t.Fatalf("seal: %v", err)
	}
	err := r.Register("views/about", impl.IncludeTarget{Logical: "views/about", Path: "/srv/pinned/about.html", Digest: hexDigest()})
	if !errors.Is(err, impl.ErrRegistrySealed) {
		t.Fatalf("want ErrRegistrySealed, got %v", err)
	}
	got, err := r.Resolve("views/home")
	if err != nil {
		t.Fatalf("resolve after seal: %v", err)
	}
	if got.Path != tgt.Path {
		t.Fatalf("resolve after seal returned %q", got.Path)
	}
}

func TestSealIsIdempotent(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	tgt := impl.IncludeTarget{Logical: "views/home", Path: "/srv/pinned/home.html", Digest: hexDigest()}
	if err := r.Register("views/home", tgt); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := r.Seal(); err != nil {
		t.Fatalf("first seal: %v", err)
	}
	if err := r.Seal(); err != nil {
		t.Fatalf("second seal must be nil, got %v", err)
	}
	if !r.Sealed() {
		t.Fatalf("Sealed must report true")
	}
}

func TestSnapshotIsSealedCopy(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	for _, n := range []string{"views/home", "views/about"} {
		if err := r.Register(n, impl.IncludeTarget{Logical: n, Path: "/srv/pinned/" + n, Digest: hexDigest()}); err != nil {
			t.Fatalf("register %s: %v", n, err)
		}
	}
	if err := r.Seal(); err != nil {
		t.Fatalf("seal: %v", err)
	}
	snap := r.Snapshot()
	if snap.Len() != 2 {
		t.Fatalf("snapshot len = %d, want 2", snap.Len())
	}
	if !snap.Sealed() {
		t.Fatalf("snapshot must be sealed")
	}
	err := snap.Register("views/extra", impl.IncludeTarget{Logical: "views/extra", Path: "/srv/pinned/extra", Digest: hexDigest()})
	if !errors.Is(err, impl.ErrRegistrySealed) {
		t.Fatalf("snapshot register: want ErrRegistrySealed, got %v", err)
	}
	if r.Len() != 2 {
		t.Fatalf("source registry len changed to %d", r.Len())
	}
	got, err := snap.Resolve("views/about")
	if err != nil || got.Path != "/srv/pinned/views/about" {
		t.Fatalf("snapshot resolve: %+v err=%v", got, err)
	}
}

func TestNamesSortedAscending(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	for _, n := range []string{"zeta/one", "alpha/two", "mid/three"} {
		if err := r.Register(n, impl.IncludeTarget{Logical: n, Path: "/srv/pinned/" + n, Digest: hexDigest()}); err != nil {
			t.Fatalf("register %s: %v", n, err)
		}
	}
	names := r.Names()
	want := []string{"alpha/two", "mid/three", "zeta/one"}
	if len(names) != len(want) {
		t.Fatalf("names = %v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names[%d] = %q, want %q", i, names[i], want[i])
		}
	}
}

func TestLenCountsDistinctNames(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	for _, n := range []string{"a/one", "b/two", "c/three"} {
		if err := r.Register(n, impl.IncludeTarget{Logical: n, Path: "/srv/pinned/" + n, Digest: hexDigest()}); err != nil {
			t.Fatalf("register %s: %v", n, err)
		}
	}
	if got := r.Len(); got != 3 {
		t.Fatalf("len = %d, want 3", got)
	}
	if err := r.Register("a/one", impl.IncludeTarget{Logical: "a/one", Path: "/srv/pinned/dup", Digest: hexDigest()}); !errors.Is(err, impl.ErrDuplicateLogical) {
		t.Fatalf("want ErrDuplicateLogical, got %v", err)
	}
	if got := r.Len(); got != 3 {
		t.Fatalf("len after duplicate = %d, want 3", got)
	}
}

func TestClosureDedupesAndExpands(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	entries := map[string][]string{
		"views/a": {"views/b", "views/c"},
		"views/b": {"views/c"},
		"views/c": nil,
	}
	order := []string{"views/a", "views/b", "views/c"}
	for _, n := range order {
		tgt := impl.IncludeTarget{Logical: n, Path: "/srv/pinned/" + n, Digest: hexDigest(), Requires: entries[n]}
		if err := r.Register(n, tgt); err != nil {
			t.Fatalf("register %s: %v", n, err)
		}
	}
	got, err := r.Closure([]string{"views/a"})
	if err != nil {
		t.Fatalf("closure: %v", err)
	}
	want := []string{"views/a", "views/b", "views/c"}
	if len(got) != len(want) {
		t.Fatalf("closure = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("closure[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestClosureDetectsCycle(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	for _, n := range []string{"views/a", "views/b"} {
		req := []string{"views/b"}
		if n == "views/b" {
			req = []string{"views/a"}
		}
		if err := r.Register(n, impl.IncludeTarget{Logical: n, Path: "/srv/pinned/" + n, Digest: hexDigest(), Requires: req}); err != nil {
			t.Fatalf("register %s: %v", n, err)
		}
	}
	if _, err := r.Closure([]string{"views/a"}); !errors.Is(err, impl.ErrIncludeCycle) {
		t.Fatalf("want ErrIncludeCycle, got %v", err)
	}
}

func TestClosureEnforcesDepthLimit(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	const total = 20
	for i := 0; i < total; i++ {
		n := fmt.Sprintf("chain/n%d", i)
		var req []string
		if i+1 < total {
			req = []string{fmt.Sprintf("chain/n%d", i+1)}
		}
		if err := r.Register(n, impl.IncludeTarget{Logical: n, Path: "/srv/pinned/" + n, Digest: hexDigest(), Requires: req}); err != nil {
			t.Fatalf("register %s: %v", n, err)
		}
	}
	if _, err := r.Closure([]string{"chain/n0"}); !errors.Is(err, impl.ErrTooDeep) {
		t.Fatalf("want ErrTooDeep, got %v", err)
	}
}

func TestConcurrentResolveIsStable(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	want := impl.IncludeTarget{Logical: "views/home", Path: "/srv/pinned/views/home.html", Digest: hexDigest()}
	if err := r.Register("views/home", want); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := r.Seal(); err != nil {
		t.Fatalf("seal: %v", err)
	}
	const goroutines = 8
	const rounds = 50
	errs := make(chan error, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < rounds; j++ {
				got, err := r.Resolve("views/home")
				if err != nil {
					errs <- err
					return
				}
				if got.Path != want.Path || got.Digest != want.Digest || got.Logical != want.Logical {
					errs <- fmt.Errorf("unstable resolve: %+v", got)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent resolve: %v", err)
	}
}

func TestNormalizePreservesCaseAndShape(t *testing.T) {
	r := impl.NewRegistry("/srv/pinned")
	got, err := r.Normalize("Views/Home")
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if got != "Views/Home" {
		t.Fatalf("normalize must preserve case, got %q", got)
	}
	got, err = r.Normalize("views/home/partial")
	if err != nil {
		t.Fatalf("normalize nested: %v", err)
	}
	if got != "views/home/partial" {
		t.Fatalf("normalize nested = %q", got)
	}
}
