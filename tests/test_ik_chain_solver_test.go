package task

import (
	"errors"
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-01"
)

func twoBoneChain() *impl.IkChain {
	return impl.NewChain([]impl.Joint{{Length: 1}, {Length: 1}, {Length: 0}})
}

func threeBoneChain() *impl.IkChain {
	return impl.NewChain([]impl.Joint{{Length: 1}, {Length: 1}, {Length: 1}, {Length: 0}})
}

func dist(a, b impl.Vec3) float64 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	dz := a.Z - b.Z
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func mustSolve(t *testing.T, c *impl.IkChain, iters int) impl.Pose {
	t.Helper()
	pose, ok := c.Solve(iters, 1)
	if !ok {
		t.Fatalf("solve reported failure")
	}
	return pose
}

func TestJointCountAndChainLength(t *testing.T) {
	c := twoBoneChain()
	if got := c.JointCount(); got != 3 {
		t.Fatalf("joint count = %d, want 3", got)
	}
	if got := c.ChainLength(); math.Abs(got-2) > 1e-9 {
		t.Fatalf("chain length = %v, want 2", got)
	}
	empty := impl.NewChain(nil)
	if got := empty.JointCount(); got != 0 {
		t.Fatalf("empty chain joint count = %d, want 0", got)
	}
	if got := empty.ChainLength(); got != 0 {
		t.Fatalf("empty chain length = %v, want 0", got)
	}
}

func TestSetTargetRoundTrip(t *testing.T) {
	c := twoBoneChain()
	target := impl.Vec3{X: 1, Y: 2, Z: 3}
	c.SetTarget(target)
	got := c.Target()
	if got.X != 1 || got.Y != 2 || got.Z != 3 {
		t.Fatalf("target = %+v, want {1 2 3}", got)
	}
}

func TestSolveTwoBoneReachesTarget(t *testing.T) {
	c := twoBoneChain()
	c.SetTarget(impl.Vec3{X: 1.5, Y: 0.5})
	pose := mustSolve(t, c, 16)
	if !pose.Reachable {
		t.Fatalf("pose is not marked reachable")
	}
	if len(pose.Angles) != 3 {
		t.Fatalf("angles = %d, want 3", len(pose.Angles))
	}
	for i, a := range pose.Angles {
		if math.IsNaN(float64(a)) || math.IsInf(float64(a), 0) {
			t.Fatalf("angle %d = %v, want a finite value", i, a)
		}
	}
	if d := dist(pose.End, impl.Vec3{X: 1.5, Y: 0.5}); d > 1e-6 {
		t.Fatalf("end = %+v, want the target, distance %v", pose.End, d)
	}
	if d := dist(c.End(), impl.Vec3{X: 1.5, Y: 0.5}); d > 1e-6 {
		t.Fatalf("chain end = %+v, want the target, distance %v", c.End(), d)
	}
}

func TestSolveThreeBoneReachesTarget(t *testing.T) {
	c := threeBoneChain()
	target := impl.Vec3{X: 1.5, Y: 1}
	c.SetTarget(target)
	pose := mustSolve(t, c, 32)
	if !pose.Reachable {
		t.Fatalf("pose is not marked reachable")
	}
	if d := dist(pose.End, target); d > 1e-2 {
		t.Fatalf("end = %+v, want within 0.01 of %+v, distance %v", pose.End, target, d)
	}
	if dist(pose.End, target) > dist(impl.Vec3{X: 1, Y: 0}, target) {
		t.Fatalf("end did not move towards the target")
	}
}

func TestSolveIsDeterministic(t *testing.T) {
	c := twoBoneChain()
	c.SetTarget(impl.Vec3{X: 1.2, Y: 0.8})
	first := mustSolve(t, c, 16)
	c.Reset()
	second := mustSolve(t, c, 16)
	if len(first.Angles) != len(second.Angles) {
		t.Fatalf("angle slices differ in length: %d vs %d", len(first.Angles), len(second.Angles))
	}
	for i := range first.Angles {
		if first.Angles[i] != second.Angles[i] {
			t.Fatalf("angle %d = %v on the second solve, want %v", i, second.Angles[i], first.Angles[i])
		}
	}
	if d := dist(first.End, second.End); d > 1e-12 {
		t.Fatalf("end differs between identical solves by %v", d)
	}
}

func TestSetLimitRejectsBadIndexAndRoot(t *testing.T) {
	c := twoBoneChain()
	if err := c.SetLimit(-1, -0.5, 0.5); !errors.Is(err, impl.ErrBadIndex) {
		t.Fatalf("negative index: want ErrBadIndex, got %v", err)
	}
	if err := c.SetLimit(3, -0.5, 0.5); !errors.Is(err, impl.ErrBadIndex) {
		t.Fatalf("index past the end: want ErrBadIndex, got %v", err)
	}
	if err := c.SetLimit(0, -0.5, 0.5); !errors.Is(err, impl.ErrRootLocked) {
		t.Fatalf("root joint: want ErrRootLocked, got %v", err)
	}
}

func TestSetLimitRejectsExcessiveWrapSpan(t *testing.T) {
	c := twoBoneChain()
	if err := c.SetLimit(1, impl.Radian(0.5), impl.Radian(0.2)); !errors.Is(err, impl.ErrBadLimit) {
		t.Fatalf("excessive wrap span: want ErrBadLimit, got %v", err)
	}
}

func TestSetLimitRejectsOutOfPiRange(t *testing.T) {
	c := twoBoneChain()
	if err := c.SetLimit(1, impl.Radian(-4), impl.Radian(0.2)); !errors.Is(err, impl.ErrBadLimit) {
		t.Fatalf("low limit past -pi: want ErrBadLimit, got %v", err)
	}
	if err := c.SetLimit(1, impl.Radian(-0.2), impl.Radian(4)); !errors.Is(err, impl.ErrBadLimit) {
		t.Fatalf("high limit past pi: want ErrBadLimit, got %v", err)
	}
}

func TestSetLimitRoundTrip(t *testing.T) {
	c := twoBoneChain()
	if err := c.SetLimit(1, impl.Radian(0.05), impl.Radian(0.1)); err != nil {
		t.Fatalf("set limit: %v", err)
	}
	lo, hi, ok := c.Limit(1)
	if !ok || lo != impl.Radian(0.05) || hi != impl.Radian(0.1) {
		t.Fatalf("limit = %v %v ok=%v, want 0.05 0.1", lo, hi, ok)
	}
	if _, _, ok := c.Limit(2); ok {
		t.Fatalf("an unset joint reported a limit")
	}
	if _, _, ok := c.Limit(-1); ok {
		t.Fatalf("an out of range index reported a limit")
	}
}

func TestSolveRespectsJointLimit(t *testing.T) {
	c := twoBoneChain()
	if err := c.SetLimit(1, impl.Radian(0.05), impl.Radian(0.1)); err != nil {
		t.Fatalf("set limit: %v", err)
	}
	target := impl.Vec3{X: 1.9, Y: 0.2}
	c.SetTarget(target)
	pose := mustSolve(t, c, 32)
	if !pose.Reachable {
		t.Fatalf("pose is not marked reachable")
	}
	if d := dist(pose.End, target); d > 1e-2 {
		t.Fatalf("end = %+v, want within 0.01 of %+v, distance %v", pose.End, target, d)
	}
	angle, ok := c.JointAngle(1)
	if !ok {
		t.Fatalf("joint angle 1 is not available")
	}
	if float64(angle) < 0.05-1e-9 || float64(angle) > 0.1+1e-9 {
		t.Fatalf("joint angle 1 = %v, want it clamped to [0.05,0.1]", angle)
	}
}

func TestJointAngleRejectsBadIndex(t *testing.T) {
	c := twoBoneChain()
	c.SetTarget(impl.Vec3{X: 1.5, Y: 0.5})
	mustSolve(t, c, 16)
	if _, ok := c.JointAngle(-1); ok {
		t.Fatalf("negative index reported an angle")
	}
	if _, ok := c.JointAngle(3); ok {
		t.Fatalf("index past the end reported an angle")
	}
	if a, ok := c.JointAngle(0); !ok || a != 0 {
		t.Fatalf("root angle = %v ok=%v, want 0", a, ok)
	}
}

func TestResetRestoresRestPose(t *testing.T) {
	c := twoBoneChain()
	c.SetTarget(impl.Vec3{X: 1.5, Y: 0.5})
	mustSolve(t, c, 16)
	c.Reset()
	for i := 0; i < c.JointCount(); i++ {
		a, ok := c.JointAngle(i)
		if !ok || a != 0 {
			t.Fatalf("angle %d = %v ok=%v after reset, want 0", i, a, ok)
		}
	}
	if d := dist(c.End(), impl.Vec3{X: 2}); d > 1e-9 {
		t.Fatalf("end = %+v after reset, want the straight rest pose {2 0 0}", c.End())
	}
}

func TestSnapshotRestoreReproducesPose(t *testing.T) {
	c := twoBoneChain()
	c.SetTarget(impl.Vec3{X: 1.5, Y: 0.5})
	mustSolve(t, c, 16)
	snap := c.Snapshot()
	if snap.JointCount != 3 || len(snap.Angles) != 3 {
		t.Fatalf("snapshot = %+v, want three joint angles", snap)
	}
	c.SetTarget(impl.Vec3{X: 1.2, Y: 0.9})
	mustSolve(t, c, 16)
	c.Restore(snap)
	if d := dist(c.End(), snapEnd(snap)); d > 1e-9 {
		t.Fatalf("end after restore differs from the snapshot by %v", d)
	}
	for i, want := range snap.Angles {
		got, ok := c.JointAngle(i)
		if !ok || got != want {
			t.Fatalf("angle %d = %v ok=%v after restore, want %v", i, got, ok, want)
		}
	}
}

func snapEnd(s impl.ChainSnapshot) impl.Vec3 {
	var sum float64
	var x, y float64
	for i := 0; i < s.JointCount-1; i++ {
		sum += float64(s.Angles[i])
		x += math.Cos(sum)
		y += math.Sin(sum)
	}
	return impl.Vec3{X: x, Y: y}
}

func TestRestoreIgnoresMismatchedSnapshot(t *testing.T) {
	c := twoBoneChain()
	c.SetTarget(impl.Vec3{X: 1.5, Y: 0.5})
	mustSolve(t, c, 16)
	before, ok := c.JointAngle(1)
	if !ok {
		t.Fatalf("joint angle 1 is not available")
	}
	bad := impl.ChainSnapshot{
		JointCount: 99,
		Angles:     []impl.Radian{1, 2, 3},
		Target:     impl.Vec3{X: 9, Y: 9},
	}
	c.Restore(bad)
	after, ok := c.JointAngle(1)
	if !ok || after != before {
		t.Fatalf("angle 1 = %v ok=%v after a mismatched restore, want %v", after, ok, before)
	}
}

func TestConcurrentReadersSeeStablePose(t *testing.T) {
	c := twoBoneChain()
	c.SetTarget(impl.Vec3{X: 1.5, Y: 0.5})
	mustSolve(t, c, 16)
	want, ok := c.JointAngle(1)
	if !ok {
		t.Fatalf("joint angle 1 is not available")
	}
	const workers = 16
	var wg sync.WaitGroup
	var mu sync.Mutex
	failures := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snap := c.Snapshot()
			angle, ok := c.JointAngle(1)
			mu.Lock()
			defer mu.Unlock()
			if !ok || angle != want || len(snap.Angles) != 3 {
				failures++
			}
		}()
	}
	wg.Wait()
	if failures != 0 {
		t.Fatalf("unstable concurrent reads = %d, want 0", failures)
	}
}
