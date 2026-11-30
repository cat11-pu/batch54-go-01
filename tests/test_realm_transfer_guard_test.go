package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-09"
)

type transferClock struct {
	now time.Time
}

func (c *transferClock) Now() time.Time { return c.now }

func newGuard() *impl.TransferGuard {
	clock := &transferClock{now: time.Unix(1700000000, 0).UTC()}
	return impl.NewTransferGuard(impl.TransferConfig{
		Cooldown:       time.Hour,
		TargetCapacity: 4,
		MaxAssets:      4,
		MaxBytes:       1024,
	}, clock.Now)
}

func mustApply(t *testing.T, g *impl.TransferGuard, playerID, fromRealm, toRealm string) impl.TransferJob {
	t.Helper()
	job, err := g.Apply(playerID, fromRealm, toRealm)
	if err != nil {
		t.Fatalf("apply %s: %v", playerID, err)
	}
	return job
}

func mustFrozenJob(t *testing.T, g *impl.TransferGuard) impl.TransferJob {
	t.Helper()
	job := mustApply(t, g, "p1", "realm-a", "realm-b")
	if err := g.Freeze(job.ID); err != nil {
		t.Fatalf("freeze %s: %v", job.ID, err)
	}
	return job
}

func mustCarriedJob(t *testing.T, g *impl.TransferGuard, assets []impl.AssetRef) impl.TransferJob {
	t.Helper()
	job := mustFrozenJob(t, g)
	if _, err := g.Carry(job.ID, assets); err != nil {
		t.Fatalf("carry %s: %v", job.ID, err)
	}
	return job
}

func TestApplyRejectsEmptyPlayer(t *testing.T) {
	g := newGuard()
	_, err := g.Apply("", "realm-a", "realm-b")
	if !errors.Is(err, impl.ErrInvalidPlayer) {
		t.Fatalf("want ErrInvalidPlayer, got %v", err)
	}
}

func TestApplyRejectsSameRealm(t *testing.T) {
	g := newGuard()
	_, err := g.Apply("p1", "realm-a", "realm-a")
	if !errors.Is(err, impl.ErrSameRealm) {
		t.Fatalf("want ErrSameRealm, got %v", err)
	}
}

func TestApplyRespectsTargetCapacity(t *testing.T) {
	clock := &transferClock{now: time.Unix(1700000000, 0).UTC()}
	g := impl.NewTransferGuard(impl.TransferConfig{
		Cooldown:       time.Hour,
		TargetCapacity: 1,
		MaxAssets:      4,
		MaxBytes:       1024,
	}, clock.Now)
	mustApply(t, g, "p1", "realm-a", "realm-c")
	_, err := g.Apply("p2", "realm-a", "realm-c")
	if !errors.Is(err, impl.ErrRealmFull) {
		t.Fatalf("want ErrRealmFull, got %v", err)
	}
}

func TestFreezeRejectsUnknownJob(t *testing.T) {
	g := newGuard()
	if err := g.Freeze("job-404"); !errors.Is(err, impl.ErrJobNotFound) {
		t.Fatalf("want ErrJobNotFound, got %v", err)
	}
}

func TestFreezeRequiresAppliedState(t *testing.T) {
	g := newGuard()
	job := mustApply(t, g, "p1", "realm-a", "realm-b")
	if err := g.Freeze(job.ID); err != nil {
		t.Fatalf("first freeze: %v", err)
	}
	if err := g.Freeze(job.ID); !errors.Is(err, impl.ErrBadState) {
		t.Fatalf("want ErrBadState, got %v", err)
	}
}

func TestCarryRequiresFrozenState(t *testing.T) {
	g := newGuard()
	job := mustApply(t, g, "p1", "realm-a", "realm-b")
	_, err := g.Carry(job.ID, []impl.AssetRef{{Kind: impl.AssetKindItem, ID: "i1", Bytes: 10}})
	if !errors.Is(err, impl.ErrBadState) {
		t.Fatalf("want ErrBadState, got %v", err)
	}
}

func TestCarrySkipsUnsupportedAssets(t *testing.T) {
	g := newGuard()
	job := mustFrozenJob(t, g)
	res, err := g.Carry(job.ID, []impl.AssetRef{
		{Kind: impl.AssetKindItem, ID: "i1", Bytes: 10},
		{Kind: impl.AssetKindRealmBound, ID: "b1", Bytes: 20},
		{Kind: impl.AssetKindGold, ID: "g1", Bytes: 5},
	})
	if err != nil {
		t.Fatalf("carry: %v", err)
	}
	if res.Carried != 2 || res.Skipped != 1 || res.Bytes != 15 {
		t.Fatalf("unexpected carry result: %+v", res)
	}
	assets, err := g.Assets(job.ID)
	if err != nil {
		t.Fatalf("assets: %v", err)
	}
	if len(assets) != 2 {
		t.Fatalf("want 2 carried assets, got %d", len(assets))
	}
}

func TestCarryRejectsEmptyAssetID(t *testing.T) {
	g := newGuard()
	job := mustFrozenJob(t, g)
	_, err := g.Carry(job.ID, []impl.AssetRef{{Kind: impl.AssetKindItem, ID: "", Bytes: 1}})
	if !errors.Is(err, impl.ErrInvalidAsset) {
		t.Fatalf("want ErrInvalidAsset, got %v", err)
	}
}

func TestCarryRejectsDuplicateAsset(t *testing.T) {
	g := newGuard()
	job := mustFrozenJob(t, g)
	_, err := g.Carry(job.ID, []impl.AssetRef{
		{Kind: impl.AssetKindItem, ID: "i1", Bytes: 1},
		{Kind: impl.AssetKindItem, ID: "i1", Bytes: 2},
	})
	if !errors.Is(err, impl.ErrDuplicateAsset) {
		t.Fatalf("want ErrDuplicateAsset, got %v", err)
	}
}

func TestCarryRejectsOverAssetLimit(t *testing.T) {
	clock := &transferClock{now: time.Unix(1700000000, 0).UTC()}
	g := impl.NewTransferGuard(impl.TransferConfig{
		Cooldown:       time.Hour,
		TargetCapacity: 4,
		MaxAssets:      2,
		MaxBytes:       1024,
	}, clock.Now)
	job := mustFrozenJob(t, g)
	_, err := g.Carry(job.ID, []impl.AssetRef{
		{Kind: impl.AssetKindItem, ID: "i1", Bytes: 1},
		{Kind: impl.AssetKindItem, ID: "i2", Bytes: 1},
		{Kind: impl.AssetKindItem, ID: "i3", Bytes: 1},
	})
	if !errors.Is(err, impl.ErrAssetLimit) {
		t.Fatalf("want ErrAssetLimit, got %v", err)
	}
}

func TestCommitRejectsEmptyTicket(t *testing.T) {
	g := newGuard()
	job := mustCarriedJob(t, g, []impl.AssetRef{{Kind: impl.AssetKindItem, ID: "i1", Bytes: 1}})
	if err := g.Commit(job.ID, ""); !errors.Is(err, impl.ErrInvalidTicket) {
		t.Fatalf("want ErrInvalidTicket, got %v", err)
	}
}

func TestCommitMovesJobToCommitted(t *testing.T) {
	g := newGuard()
	job := mustCarriedJob(t, g, []impl.AssetRef{{Kind: impl.AssetKindItem, ID: "i1", Bytes: 1}})
	if err := g.Commit(job.ID, "ticket-1"); err != nil {
		t.Fatalf("commit: %v", err)
	}
	state, err := g.Status(job.ID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if state != impl.JobCommitted {
		t.Fatalf("want committed, got %s", state)
	}
}

func TestAbortReleasesJob(t *testing.T) {
	g := newGuard()
	job := mustFrozenJob(t, g)
	if err := g.Abort(job.ID, "player cancelled"); err != nil {
		t.Fatalf("abort: %v", err)
	}
	state, err := g.Status(job.ID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if state != impl.JobAborted {
		t.Fatalf("want aborted, got %s", state)
	}
	if err := g.Abort(job.ID, "again"); !errors.Is(err, impl.ErrBadState) {
		t.Fatalf("want ErrBadState, got %v", err)
	}
}

func TestStatusRejectsUnknownJob(t *testing.T) {
	g := newGuard()
	if _, err := g.Status("job-404"); !errors.Is(err, impl.ErrJobNotFound) {
		t.Fatalf("want ErrJobNotFound, got %v", err)
	}
}

func TestSnapshotRestoreKeepsJob(t *testing.T) {
	g := newGuard()
	job := mustCarriedJob(t, g, []impl.AssetRef{{Kind: impl.AssetKindItem, ID: "i1", Bytes: 1}})
	state := g.Snapshot()
	restored := impl.NewTransferGuard(impl.TransferConfig{
		Cooldown:       time.Hour,
		TargetCapacity: 4,
		MaxAssets:      4,
		MaxBytes:       1024,
	}, time.Now)
	if err := restored.Restore(state); err != nil {
		t.Fatalf("restore: %v", err)
	}
	got, err := restored.Status(job.ID)
	if err != nil {
		t.Fatalf("status after restore: %v", err)
	}
	if got != impl.JobCarried {
		t.Fatalf("want carried after restore, got %s", got)
	}
	assets, err := restored.Assets(job.ID)
	if err != nil || len(assets) != 1 {
		t.Fatalf("assets after restore: %v %+v", err, assets)
	}
}
