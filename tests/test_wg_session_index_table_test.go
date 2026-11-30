package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-11"
)

func testTable() *impl.Table {
	return impl.NewTable(impl.TableConfig{
		MaxIndexes:         8,
		RekeyAfterMessages: 1 << 60,
		RekeyAfter:         120 * time.Second,
	})
}

func installPair(t *testing.T, tbl *impl.Table, local, remote uint32, epoch uint64) {
	t.Helper()
	if err := tbl.InstallPair(local, remote, epoch, time.Unix(1000, 0)); err != nil {
		t.Fatalf("InstallPair(%d,%d,%d): %v", local, remote, epoch, err)
	}
}

func TestAllocLocalIndexReturnsUniqueNonZero(t *testing.T) {
	tbl := testTable()
	a, err := tbl.AllocLocalIndex()
	if err != nil {
		t.Fatalf("first alloc: %v", err)
	}
	b, err := tbl.AllocLocalIndex()
	if err != nil {
		t.Fatalf("second alloc: %v", err)
	}
	if a == 0 || b == 0 || a == b {
		t.Fatalf("want two distinct non-zero indexes, got %d and %d", a, b)
	}
}

func TestAllocLocalIndexExhaustsCapacity(t *testing.T) {
	tbl := impl.NewTable(impl.TableConfig{
		MaxIndexes:         2,
		RekeyAfterMessages: 1 << 60,
		RekeyAfter:         120 * time.Second,
	})
	if _, err := tbl.AllocLocalIndex(); err != nil {
		t.Fatalf("first alloc: %v", err)
	}
	if _, err := tbl.AllocLocalIndex(); err != nil {
		t.Fatalf("second alloc: %v", err)
	}
	if _, err := tbl.AllocLocalIndex(); !errors.Is(err, impl.ErrIndexExhausted) {
		t.Fatalf("want ErrIndexExhausted, got %v", err)
	}
}

func TestInstallPairRejectsZeroIndexes(t *testing.T) {
	tbl := testTable()
	if err := tbl.InstallPair(0, 5, 1, time.Unix(2000, 0)); !errors.Is(err, impl.ErrInvalidIndex) {
		t.Fatalf("want ErrInvalidIndex for zero local, got %v", err)
	}
	if err := tbl.InstallPair(5, 0, 1, time.Unix(2000, 0)); !errors.Is(err, impl.ErrInvalidIndex) {
		t.Fatalf("want ErrInvalidIndex for zero remote, got %v", err)
	}
}

func TestInstallPairRejectsDuplicateLocalIndex(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	if err := tbl.InstallPair(100, 300, 2, time.Unix(3000, 0)); !errors.Is(err, impl.ErrIndexInUse) {
		t.Fatalf("want ErrIndexInUse, got %v", err)
	}
}

func TestInstallPairRejectsDuplicateEpoch(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	if err := tbl.InstallPair(101, 201, 1, time.Unix(4000, 0)); !errors.Is(err, impl.ErrEpochExists) {
		t.Fatalf("want ErrEpochExists, got %v", err)
	}
}

func TestPromoteActivatesEpoch(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	if err := tbl.Promote(1); err != nil {
		t.Fatalf("Promote: %v", err)
	}
	if got := tbl.CurrentEpoch(); got != 1 {
		t.Fatalf("want current epoch 1, got %d", got)
	}
	slot, ok := tbl.SendSlot()
	if !ok || slot.LocalIndex != 100 || slot.Epoch != 1 {
		t.Fatalf("want sending slot 100/epoch1, got ok=%v slot=%+v", ok, slot)
	}
}

func TestPromoteRejectsOlderEpoch(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	installPair(t, tbl, 101, 201, 2)
	if err := tbl.Promote(1); err != nil {
		t.Fatalf("Promote 1: %v", err)
	}
	if err := tbl.Promote(2); err != nil {
		t.Fatalf("Promote 2: %v", err)
	}
	if err := tbl.Promote(1); !errors.Is(err, impl.ErrStaleEpoch) {
		t.Fatalf("want ErrStaleEpoch, got %v", err)
	}
}

func TestPromoteRejectsUnknownEpoch(t *testing.T) {
	tbl := testTable()
	if err := tbl.Promote(9); !errors.Is(err, impl.ErrUnknownEpoch) {
		t.Fatalf("want ErrUnknownEpoch, got %v", err)
	}
}

func TestResolveRecvFindsCurrentSlot(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	if err := tbl.Promote(1); err != nil {
		t.Fatalf("Promote: %v", err)
	}
	slot, ok := tbl.ResolveRecv(100)
	if !ok || slot.RemoteIndex != 200 || slot.Epoch != 1 {
		t.Fatalf("want slot 200/epoch1, got ok=%v slot=%+v", ok, slot)
	}
}

func TestResolveRecvMissReturnsFalse(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	if err := tbl.Promote(1); err != nil {
		t.Fatalf("Promote: %v", err)
	}
	if _, ok := tbl.ResolveRecv(100); !ok {
		t.Fatalf("current index must resolve")
	}
	if slot, ok := tbl.ResolveRecv(999); ok || slot != nil {
		t.Fatalf("unknown index must miss, got ok=%v slot=%+v", ok, slot)
	}
}

func TestResolveRecvKeepsPreviousGeneration(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	if err := tbl.Promote(1); err != nil {
		t.Fatalf("Promote 1: %v", err)
	}
	installPair(t, tbl, 101, 201, 2)
	if err := tbl.Promote(2); err != nil {
		t.Fatalf("Promote 2: %v", err)
	}
	slot, ok := tbl.ResolveRecv(100)
	if !ok || slot.Epoch != 1 {
		t.Fatalf("previous generation must still resolve, got ok=%v slot=%+v", ok, slot)
	}
	send, ok := tbl.SendSlot()
	if !ok || send.Epoch != 2 {
		t.Fatalf("want sending epoch 2, got ok=%v slot=%+v", ok, send)
	}
}

func TestRetireBeforeRemovesOldSlots(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	installPair(t, tbl, 101, 201, 2)
	if err := tbl.Promote(1); err != nil {
		t.Fatalf("Promote 1: %v", err)
	}
	if err := tbl.Promote(2); err != nil {
		t.Fatalf("Promote 2: %v", err)
	}
	if got := tbl.RetireBefore(2); got != 1 {
		t.Fatalf("want 1 retired slot, got %d", got)
	}
	if _, ok := tbl.ResolveRecv(100); ok {
		t.Fatalf("retired index must no longer resolve")
	}
	if _, ok := tbl.ResolveRecv(101); !ok {
		t.Fatalf("current index must remain after retire")
	}
}

func TestReleaseLocalIndexMarksFree(t *testing.T) {
	tbl := testTable()
	idx, err := tbl.AllocLocalIndex()
	if err != nil {
		t.Fatalf("AllocLocalIndex: %v", err)
	}
	if err := tbl.ReleaseLocalIndex(idx); err != nil {
		t.Fatalf("ReleaseLocalIndex: %v", err)
	}
	if got := tbl.Stats().Free; got != 1 {
		t.Fatalf("want 1 free index, got %d", got)
	}
	if err := tbl.ReleaseLocalIndex(999); !errors.Is(err, impl.ErrUnknownIndex) {
		t.Fatalf("want ErrUnknownIndex, got %v", err)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	tbl := testTable()
	installPair(t, tbl, 100, 200, 1)
	if err := tbl.Promote(1); err != nil {
		t.Fatalf("Promote: %v", err)
	}
	state, err := tbl.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	restored := testTable()
	if err := restored.Restore(state); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := restored.CurrentEpoch(); got != 1 {
		t.Fatalf("want restored current epoch 1, got %d", got)
	}
	slot, ok := restored.ResolveRecv(100)
	if !ok || slot.Epoch != 1 || slot.RemoteIndex != 200 {
		t.Fatalf("want restored slot 200/epoch1, got ok=%v slot=%+v", ok, slot)
	}
	if got := restored.Stats().Slots; got != 1 {
		t.Fatalf("want 1 restored slot, got %d", got)
	}
}

func TestNeedsRekeyUnknownEpochRequestsRekey(t *testing.T) {
	tbl := testTable()
	if !tbl.NeedsRekey(99, time.Unix(5000, 0)) {
		t.Fatalf("unknown epoch must request rekey")
	}
}
