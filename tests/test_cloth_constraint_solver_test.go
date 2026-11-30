package task

import (
	"errors"
	"math"
	"testing"

	impl "gsb/batch54-go-game-b-02"
)

func nearVec(a, b impl.Vec3, eps float64) bool {
	return math.Abs(a.X-b.X) <= eps && math.Abs(a.Y-b.Y) <= eps && math.Abs(a.Z-b.Z) <= eps
}

func TestNewClothBuildsRowMajorGrid(t *testing.T) {
	c := impl.NewCloth(3, 2, 0.5)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	if got := c.VertexCount(); got != 6 {
		t.Fatalf("vertex count = %d, want 6", got)
	}
	pos := c.Positions()
	if len(pos) != 6 {
		t.Fatalf("positions len = %d, want 6", len(pos))
	}
	want := []impl.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 0.5, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 0, Y: 0.5, Z: 0},
		{X: 0.5, Y: 0.5, Z: 0},
		{X: 1, Y: 0.5, Z: 0},
	}
	for i := range want {
		if !nearVec(pos[i], want[i], 1e-12) {
			t.Fatalf("position[%d] = %+v, want %+v", i, pos[i], want[i])
		}
	}
}

func TestNewClothRejectsInvalidSize(t *testing.T) {
	if c := impl.NewCloth(0, 3, 1); c != nil {
		t.Fatal("zero width must give nil")
	}
	if c := impl.NewCloth(3, -1, 1); c != nil {
		t.Fatal("negative height must give nil")
	}
	if c := impl.NewCloth(2, 2, 0); c != nil {
		t.Fatal("zero spacing must give nil")
	}
}

func TestNewClothEnforcesVertexLimit(t *testing.T) {
	if c := impl.NewCloth(65, 64, 1); c != nil {
		t.Fatal("4160 vertices must give nil")
	}
	if c := impl.NewCloth(64, 64, 1); c == nil {
		t.Fatal("4096 vertices must be accepted")
	}
}

func TestAddPinMarksVertex(t *testing.T) {
	c := impl.NewCloth(2, 3, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	if err := c.AddPin(0); err != nil {
		t.Fatalf("add pin: %v", err)
	}
	if !c.IsPinned(0) {
		t.Fatal("vertex 0 must be pinned")
	}
	if c.IsPinned(1) {
		t.Fatal("vertex 1 must not be pinned")
	}
	if got := c.PinCount(); got != 1 {
		t.Fatalf("pin count = %d, want 1", got)
	}
}

func TestAddPinRejectsDuplicate(t *testing.T) {
	c := impl.NewCloth(2, 3, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	if err := c.AddPin(2); err != nil {
		t.Fatalf("first pin: %v", err)
	}
	if err := c.AddPin(2); !errors.Is(err, impl.ErrPinDuplicate) {
		t.Fatalf("want ErrPinDuplicate, got %v", err)
	}
	if got := c.PinCount(); got != 1 {
		t.Fatalf("pin count after duplicate = %d, want 1", got)
	}
}

func TestAddPinRejectsOutOfRange(t *testing.T) {
	c := impl.NewCloth(2, 3, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	if err := c.AddPin(6); !errors.Is(err, impl.ErrIndexOutOfRange) {
		t.Fatalf("want ErrIndexOutOfRange for 6, got %v", err)
	}
	if err := c.AddPin(-1); !errors.Is(err, impl.ErrIndexOutOfRange) {
		t.Fatalf("want ErrIndexOutOfRange for -1, got %v", err)
	}
	if got := c.PinCount(); got != 0 {
		t.Fatalf("pin count = %d, want 0", got)
	}
}

func TestStepSubstepCount(t *testing.T) {
	c := impl.NewCloth(2, 2, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	if st := c.Step(1.0 / impl.SubstepRate); st.Substeps != 1 {
		t.Fatalf("substeps for one frame = %d, want 1", st.Substeps)
	}
	if st := c.Step(4.0 / impl.SubstepRate); st.Substeps != 4 {
		t.Fatalf("substeps for four frames = %d, want 4", st.Substeps)
	}
}

func TestResetRestoresRestState(t *testing.T) {
	c := impl.NewCloth(2, 2, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	if err := c.ApplyImpulse(0, impl.Vec3{X: 0, Y: 0, Z: -3}); err != nil {
		t.Fatalf("impulse: %v", err)
	}
	c.Step(1.0 / impl.SubstepRate)
	c.Reset()
	pos := c.Positions()
	vel := c.Velocities()
	if len(pos) != 4 || len(vel) != 4 {
		t.Fatalf("len(pos)=%d len(vel)=%d, want 4/4", len(pos), len(vel))
	}
	if !nearVec(pos[3], impl.Vec3{X: 1, Y: 1, Z: 0}, 1e-12) {
		t.Fatalf("vertex 3 after reset = %+v, want rest position", pos[3])
	}
	for i := range vel {
		if !nearVec(vel[i], impl.Vec3{X: 0, Y: 0, Z: 0}, 1e-12) {
			t.Fatalf("velocity[%d] after reset = %+v, want zero", i, vel[i])
		}
	}
}

func TestApplyImpulseSetsVelocity(t *testing.T) {
	c := impl.NewCloth(2, 2, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	if err := c.ApplyImpulse(2, impl.Vec3{X: 1, Y: 0, Z: 0}); err != nil {
		t.Fatalf("impulse: %v", err)
	}
	vel := c.Velocities()
	if len(vel) != 4 {
		t.Fatalf("velocities len = %d, want 4", len(vel))
	}
	if math.Abs(vel[2].X-1) > 1e-12 {
		t.Fatalf("velocity[2].X = %v, want 1", vel[2].X)
	}
	if math.Abs(vel[0].X) > 1e-12 {
		t.Fatalf("velocity[0].X = %v, want 0", vel[0].X)
	}
	if err := c.ApplyImpulse(4, impl.Vec3{X: 0, Y: 0, Z: 0}); !errors.Is(err, impl.ErrIndexOutOfRange) {
		t.Fatalf("want ErrIndexOutOfRange, got %v", err)
	}
}

func TestConstraintCountForGrid(t *testing.T) {
	c := impl.NewCloth(3, 3, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	if got := c.ConstraintCount(); got != 26 {
		t.Fatalf("constraint count = %d, want 26", got)
	}
}

func TestConstrainClampsIterations(t *testing.T) {
	c := impl.NewCloth(3, 3, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	c.Constrain(0)
	if got := c.Iterations(); got != impl.MinIterations {
		t.Fatalf("iterations for 0 = %d, want %d", got, impl.MinIterations)
	}
	c.Constrain(50)
	if got := c.Iterations(); got != impl.MaxIterations {
		t.Fatalf("iterations for 50 = %d, want %d", got, impl.MaxIterations)
	}
	c.Constrain(5)
	if got := c.Iterations(); got != 5 {
		t.Fatalf("iterations for 5 = %d, want 5", got)
	}
}

func TestStepKeepsVerticesOutsideCollider(t *testing.T) {
	c := impl.NewCloth(2, 2, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	c.SetCollider(impl.Sphere{Center: impl.Vec3{X: 0.5, Y: 0.5, Z: -1}, Radius: 0.4})
	for i := 0; i < 60; i++ {
		c.Step(1.0 / impl.SubstepRate)
	}
	pos := c.Positions()
	if len(pos) != 4 {
		t.Fatalf("positions len = %d, want 4", len(pos))
	}
	for i := range pos {
		dx := pos[i].X - 0.5
		dy := pos[i].Y - 0.5
		dz := pos[i].Z + 1
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if dist < 0.4-1e-6 {
			t.Fatalf("vertex %d at distance %v penetrates collider", i, dist)
		}
	}
}

func TestPositionsReturnsSnapshotCopy(t *testing.T) {
	c := impl.NewCloth(2, 2, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	pos := c.Positions()
	if len(pos) != 4 {
		t.Fatalf("positions len = %d, want 4", len(pos))
	}
	pos[0].X = 99
	if got := c.Positions()[0].X; math.Abs(got) > 1e-12 {
		t.Fatalf("internal position changed to %v by external slice write", got)
	}
}

func TestStepAppliesGravity(t *testing.T) {
	c := impl.NewCloth(2, 2, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	c.Step(1.0 / impl.SubstepRate)
	pos := c.Positions()
	if len(pos) != 4 {
		t.Fatalf("positions len = %d, want 4", len(pos))
	}
	if math.IsNaN(pos[0].Z) || math.IsInf(pos[0].Z, 0) {
		t.Fatalf("vertex 0 z is not finite: %v", pos[0].Z)
	}
	if pos[0].Z >= -1e-6 {
		t.Fatalf("vertex 0 z = %v, want negative after gravity", pos[0].Z)
	}
}

func TestConstraintIDsAreSequential(t *testing.T) {
	c := impl.NewCloth(3, 3, 1)
	if c == nil {
		t.Fatal("want mesh, got nil")
	}
	ids := c.ConstraintIDs()
	if len(ids) != 26 {
		t.Fatalf("constraint ids len = %d, want 26", len(ids))
	}
	for i := range ids {
		if ids[i] != i {
			t.Fatalf("constraint id at %d = %d, want %d", i, ids[i], i)
		}
	}
}
