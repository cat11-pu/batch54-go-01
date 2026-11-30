package task

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-d-24"
)

const (
	lineData = "36 35 8:0 / /data rw,relatime - ext4 /dev/sda1 rw"
	lineSub  = "37 36 8:0 / /sub rw,relatime - ext4 /dev/sda1 rw"
)

func refreshOK(t *testing.T, g *impl.MountGuard, lines ...string) impl.Delta {
	t.Helper()
	d, err := g.Refresh(strings.NewReader(strings.Join(lines, "\n")))
	if err != nil {
		t.Fatalf("Refresh(%q): %v", lines, err)
	}
	return d
}

func TestRefreshParsesSingleMount(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	ref, ok := g.Resolve(36)
	if !ok {
		t.Fatal("Resolve(36) missed")
	}
	if ref.ID != 36 || ref.ParentID != 35 {
		t.Fatalf("id/parent = %d/%d, want 36/35", ref.ID, ref.ParentID)
	}
	if ref.Major != 8 || ref.Minor != 0 {
		t.Fatalf("device = %d:%d, want 8:0", ref.Major, ref.Minor)
	}
	if ref.Root != "/" {
		t.Fatalf("root = %q, want %q", ref.Root, "/")
	}
	if ref.Mountpoint != "/data" {
		t.Fatalf("mountpoint = %q, want %q", ref.Mountpoint, "/data")
	}
	if ref.FSType != "ext4" {
		t.Fatalf("fstype = %q, want %q", ref.FSType, "ext4")
	}
	if ref.Gen == 0 {
		t.Fatal("first generation must be non-zero")
	}
	byPath, ok := g.Lookup("/data")
	if !ok || byPath.ID != 36 {
		t.Fatalf("Lookup(/data) = (%d, %v), want id 36", byPath.ID, ok)
	}
}

func TestRefreshRejectsMalformedLine(t *testing.T) {
	g := impl.NewMountGuard()
	if _, err := g.Refresh(strings.NewReader("36 35 8:0 /")); !errors.Is(err, impl.ErrParseLine) {
		t.Fatalf("truncated line: want ErrParseLine, got %v", err)
	}
	if _, err := g.Refresh(strings.NewReader("36 35 8:0 / /data rw ext4 /dev/sda1 rw")); !errors.Is(err, impl.ErrParseLine) {
		t.Fatalf("missing separator: want ErrParseLine, got %v", err)
	}
}

func TestRefreshRejectsBadDeviceField(t *testing.T) {
	g := impl.NewMountGuard()
	if _, err := g.Refresh(strings.NewReader("36 35 8 / /data rw - ext4 /dev/sda1 rw")); !errors.Is(err, impl.ErrParseLine) {
		t.Fatalf("device without colon: want ErrParseLine, got %v", err)
	}
	if _, err := g.Refresh(strings.NewReader("36 35 8:x / /data rw - ext4 /dev/sda1 rw")); !errors.Is(err, impl.ErrParseLine) {
		t.Fatalf("non-numeric minor: want ErrParseLine, got %v", err)
	}
}

func TestRefreshIncrementsGeneration(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	refreshOK(t, g, lineData)
	if got := g.Generation(); got != 2 {
		t.Fatalf("Generation = %d, want 2", got)
	}
	if got := g.Len(); got != 1 {
		t.Fatalf("Len = %d, want 1", got)
	}
}

func TestResolveUnknownReturnsFalse(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	if _, ok := g.Resolve(999); ok {
		t.Fatal("Resolve(999) must miss")
	}
}

func TestLookupUnknownReturnsFalse(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	if _, ok := g.Lookup("/nope"); ok {
		t.Fatal("Lookup(/nope) must miss")
	}
}

func TestRefreshRejectsTooManyMounts(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < impl.MaxMounts+1; i++ {
		fmt.Fprintf(&sb, "%d %d 8:0 / /mnt/%d rw - ext4 /dev/sda1 rw\n", i+1, i, i)
	}
	g := impl.NewMountGuard()
	if _, err := g.Refresh(strings.NewReader(sb.String())); !errors.Is(err, impl.ErrTableFull) {
		t.Fatalf("want ErrTableFull, got %v", err)
	}
}

func TestGuardAcceptsMatchingRef(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	ref, ok := g.Resolve(36)
	if !ok {
		t.Fatal("Resolve(36) missed")
	}
	if err := g.Guard(36, ref); err != nil {
		t.Fatalf("Guard with current ref: %v", err)
	}
}

func TestGuardRejectsMismatchedRef(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData, lineSub)
	other, ok := g.Resolve(37)
	if !ok {
		t.Fatal("Resolve(37) missed")
	}
	if err := g.Guard(36, other); !errors.Is(err, impl.ErrStaleMount) {
		t.Fatalf("want ErrStaleMount, got %v", err)
	}
}

func TestGuardAfterForgetReturnsStale(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	ref, ok := g.Resolve(36)
	if !ok {
		t.Fatal("Resolve(36) missed")
	}
	if !g.Forget(36) {
		t.Fatal("Forget(36) must report true")
	}
	if err := g.Guard(36, ref); !errors.Is(err, impl.ErrStaleMount) {
		t.Fatalf("want ErrStaleMount, got %v", err)
	}
}

func TestRefreshDeltaReportsAdded(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	d := refreshOK(t, g, lineData, lineSub)
	if !slices.Equal(d.Added, []uint32{37}) {
		t.Fatalf("Added = %v, want [37]", d.Added)
	}
	if len(d.Removed) != 0 {
		t.Fatalf("Removed = %v, want none", d.Removed)
	}
}

func TestRefreshDeltaReportsRemoved(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData, lineSub)
	d := refreshOK(t, g, lineData)
	if !slices.Equal(d.Removed, []uint32{37}) {
		t.Fatalf("Removed = %v, want [37]", d.Removed)
	}
	if len(d.Added) != 0 {
		t.Fatalf("Added = %v, want none", d.Added)
	}
}

func TestForgetReturnsTrueThenFalse(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	if !g.Forget(36) {
		t.Fatal("first Forget = false, want true")
	}
	if g.Forget(36) {
		t.Fatal("second Forget = true, want false")
	}
	if got := g.Len(); got != 0 {
		t.Fatalf("Len = %d, want 0", got)
	}
}

func TestBindRejectsUnknownParent(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData)
	if err := g.Bind(36, 99); !errors.Is(err, impl.ErrUnknownMount) {
		t.Fatalf("want ErrUnknownMount, got %v", err)
	}
}

func TestBindRejectsIncompatibleIdentity(t *testing.T) {
	g := impl.NewMountGuard()
	refreshOK(t, g, lineData, lineSub)
	if err := g.Bind(36, 37); !errors.Is(err, impl.ErrBindMismatch) {
		t.Fatalf("differing root: want ErrBindMismatch, got %v", err)
	}
}
