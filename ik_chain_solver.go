// Package task implements the inverse kinematics solver of one bone chain:
// two-bone analytic solve, iterative fallback, joint limits and chain snapshots.
package task

import (
	"errors"
	"math"
	"sync"
)

// MaxJoints is the hard upper bound of one bone chain.
const MaxJoints = 64

// Errors reported by the chain solver.
var (
	ErrBadIndex   = errors.New("joint index is out of range")
	ErrRootLocked = errors.New("root joint is locked")
	ErrBadLimit   = errors.New("joint limit is invalid")
)

// Vec3 is a point in the character local space.
type Vec3 struct {
	X float64
	Y float64
	Z float64
}

// Radian is an angle expressed in radians.
type Radian float64

// Joint is one joint of the chain; Length is the bone leaving this joint.
type Joint struct {
	Length float64
}

// Pose is the solved joint pose of one chain.
type Pose struct {
	Angles    []Radian
	End       Vec3
	Reachable bool
}

// ChainSnapshot is a reproducible copy of one chain pose.
type ChainSnapshot struct {
	JointCount int
	Angles     []Radian
	Target     Vec3
}

type limitRange struct {
	lo, hi Radian
	set    bool
}

// IkChain holds the joints, limits and target of one character limb.
type IkChain struct {
	mu     sync.RWMutex
	joints []Joint
	limits []limitRange
	angles []Radian
	target Vec3
	end    Vec3
	// work and pos are preallocated scratch buffers reused by Solve.
	work []Radian
	pos  []Vec3
}

// NewChain builds a chain from the given joints; at most MaxJoints are kept.
func NewChain(joints []Joint) *IkChain {
	n := len(joints)
	if n > MaxJoints {
		n = MaxJoints
	}
	c := &IkChain{
		joints: make([]Joint, n),
		limits: make([]limitRange, n),
		angles: make([]Radian, n),
		work:   make([]Radian, n),
		pos:    make([]Vec3, n),
	}
	copy(c.joints, joints[:n])
	c.end = c.fkEndLocked()
	return c
}

// JointCount reports how many joints the chain has.
func (c *IkChain) JointCount() int {
	return len(c.joints)
}

// ChainLength reports the summed bone length of the chain.
func (c *IkChain) ChainLength() float64 {
	var total float64
	for i := 0; i+1 < len(c.joints); i++ {
		total += c.joints[i].Length
	}
	return total
}

// SetTarget sets the end effector target of the chain.
func (c *IkChain) SetTarget(t Vec3) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.target = t
}

// Target returns the current end effector target.
func (c *IkChain) Target() Vec3 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.target
}

// Solve solves the chain towards the target with the given iteration budget.
func (c *IkChain) Solve(iters int, weight float64) (Pose, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	n := len(c.joints)
	current := Pose{Angles: append([]Radian(nil), c.angles...), End: c.end}
	if n == 0 || weight <= 0 || !finite(c.target) {
		return current, false
	}
	if weight > 1 {
		weight = 1
	}
	var total float64
	for i := 0; i+1 < n; i++ {
		if c.joints[i].Length == 0 {
			// A zero length bone would divide by zero; leave the pose unsolved.
			return current, false
		}
		total += c.joints[i].Length
	}
	if n < 3 || (n >= 4 && iters <= 0) {
		return current, false
	}

	t := c.target
	d := math.Sqrt(t.X*t.X + t.Y*t.Y + t.Z*t.Z)
	reachable := d <= total

	copy(c.work, c.angles)
	var solvedEnd Vec3
	if n == 3 {
		c.solveTwoBone(c.work, d)
	} else {
		c.solveIterative(c.work, iters)
	}
	switch {
	case reachable && n == 3:
		solvedEnd = t
	case reachable:
		solvedEnd = c.pos[n-1]
	default:
		// Unreachable: stop at the farthest point along the target direction.
		s := total / d
		solvedEnd = Vec3{X: t.X * s, Y: t.Y * s, Z: t.Z * s}
	}

	for i := range c.angles {
		c.angles[i] += Radian(weight) * (c.work[i] - c.angles[i])
	}
	c.angles[0] = 0
	c.end = Vec3{
		X: c.end.X + weight*(solvedEnd.X-c.end.X),
		Y: c.end.Y + weight*(solvedEnd.Y-c.end.Y),
		Z: c.end.Z + weight*(solvedEnd.Z-c.end.Z),
	}
	return Pose{Angles: append([]Radian(nil), c.angles...), End: c.end, Reachable: reachable}, reachable
}

// SetLimit configures the rotation limit of one joint.
func (c *IkChain) SetLimit(i int, lo, hi Radian) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if i < 0 || i >= len(c.joints) {
		return ErrBadIndex
	}
	if i == 0 {
		return ErrRootLocked
	}
	flo, fhi := float64(lo), float64(hi)
	if math.IsNaN(flo) || math.IsNaN(fhi) ||
		flo < -math.Pi || flo > math.Pi || fhi < -math.Pi || fhi > math.Pi {
		return ErrBadLimit
	}
	if flo > fhi && flo-fhi < math.Pi {
		// Wrap interval across +/-pi wider than pi is not allowed.
		return ErrBadLimit
	}
	c.limits[i] = limitRange{lo: lo, hi: hi, set: true}
	return nil
}

// Limit returns the configured rotation limit of one joint.
func (c *IkChain) Limit(i int) (lo, hi Radian, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if i < 0 || i >= len(c.joints) {
		return 0, 0, false
	}
	l := c.limits[i]
	if !l.set {
		return 0, 0, false
	}
	return l.lo, l.hi, true
}

// JointAngle returns the current angle of one joint.
func (c *IkChain) JointAngle(i int) (Radian, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if i < 0 || i >= len(c.joints) {
		return 0, false
	}
	if i == 0 {
		return 0, true
	}
	return c.angles[i], true
}

// Snapshot returns a reproducible copy of the current pose.
func (c *IkChain) Snapshot() ChainSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return ChainSnapshot{
		JointCount: len(c.joints),
		Angles:     append([]Radian(nil), c.angles...),
		Target:     c.target,
	}
}

// Restore applies a snapshot to the chain.
func (c *IkChain) Restore(s ChainSnapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.JointCount != len(c.joints) || len(s.Angles) != len(c.joints) {
		return
	}
	copy(c.angles, s.Angles)
	c.angles[0] = 0
	c.target = s.Target
	c.end = c.fkEndLocked()
}

// Reset puts the chain back into its straight rest pose.
func (c *IkChain) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.angles {
		c.angles[i] = 0
	}
	c.end = c.fkEndLocked()
}

// End returns the current end effector position.
func (c *IkChain) End() Vec3 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.end
}

// solveTwoBone writes the analytic two bone elbow angle into work[1].
func (c *IkChain) solveTwoBone(work []Radian, d float64) {
	l0, l1 := c.joints[0].Length, c.joints[1].Length
	cosE := (d*d - l0*l0 - l1*l1) / (2 * l0 * l1)
	if cosE > 1 {
		cosE = 1
	} else if cosE < -1 {
		cosE = -1
	}
	elbow := math.Acos(cosE)
	if lim := c.limits[1]; lim.set {
		switch {
		case inLimit(elbow, lim):
		case inLimit(-elbow, lim):
			elbow = -elbow
		default:
			elbow = clampAngle(elbow, lim)
		}
	}
	work[0] = 0
	work[1] = Radian(elbow)
}

// solveIterative runs cyclic coordinate descent over the unlocked joints.
func (c *IkChain) solveIterative(work []Radian, iters int) {
	n := len(c.joints)
	c.fkPositions(work)
	t := c.target
	for it := 0; it < iters; it++ {
		for j := n - 2; j >= 1; j-- {
			p := c.pos[j]
			ex, ey := c.pos[n-1].X-p.X, c.pos[n-1].Y-p.Y
			tx, ty := t.X-p.X, t.Y-p.Y
			if math.Hypot(ex, ey) < 1e-12 || math.Hypot(tx, ty) < 1e-12 {
				continue
			}
			delta := math.Atan2(ex*ty-ey*tx, ex*tx+ey*ty)
			a := normAngle(float64(work[j]) + delta)
			if lim := c.limits[j]; lim.set {
				a = clampAngle(a, lim)
			}
			work[j] = Radian(a)
			c.fkPositions(work)
		}
		e := c.pos[n-1]
		if math.Hypot(e.X-t.X, e.Y-t.Y) < 1e-9 {
			break
		}
	}
}

// fkPositions fills pos with the joint positions derived from work.
func (c *IkChain) fkPositions(work []Radian) {
	var sum, x, y float64
	c.pos[0] = Vec3{}
	for i := 0; i+1 < len(c.joints); i++ {
		sum += float64(work[i])
		x += c.joints[i].Length * math.Cos(sum)
		y += c.joints[i].Length * math.Sin(sum)
		c.pos[i+1] = Vec3{X: x, Y: y}
	}
}

// fkEndLocked computes the end effector position from the current angles.
func (c *IkChain) fkEndLocked() Vec3 {
	var sum, x, y float64
	for i := 0; i+1 < len(c.joints); i++ {
		sum += float64(c.angles[i])
		x += c.joints[i].Length * math.Cos(sum)
		y += c.joints[i].Length * math.Sin(sum)
	}
	return Vec3{X: x, Y: y}
}

func finite(v Vec3) bool {
	return !math.IsNaN(v.X) && !math.IsNaN(v.Y) && !math.IsNaN(v.Z) &&
		!math.IsInf(v.X, 0) && !math.IsInf(v.Y, 0) && !math.IsInf(v.Z, 0)
}

// normAngle wraps an angle into [-pi, pi).
func normAngle(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

// inLimit reports whether a lies inside the (possibly wrapping) limit range.
func inLimit(a float64, l limitRange) bool {
	a = normAngle(a)
	lo, hi := float64(l.lo), float64(l.hi)
	if lo <= hi {
		return a >= lo && a <= hi
	}
	return a >= lo || a <= hi
}

// clampAngle clamps a to the (possibly wrapping) limit range.
func clampAngle(a float64, l limitRange) float64 {
	a = normAngle(a)
	lo, hi := float64(l.lo), float64(l.hi)
	if lo <= hi {
		if a < lo {
			return lo
		}
		if a > hi {
			return hi
		}
		return a
	}
	if a >= lo || a <= hi {
		return a
	}
	if lo-a <= a-hi {
		return lo
	}
	return hi
}
