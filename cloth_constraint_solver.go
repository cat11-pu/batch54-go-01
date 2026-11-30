package task

import (
	"errors"
	"math"
	"sync"
)

// 对外错误码。
var (
	ErrInvalidSize       = errors.New("invalid size")
	ErrVertexLimit       = errors.New("vertex limit exceeded")
	ErrIndexOutOfRange   = errors.New("index out of range")
	ErrPinDuplicate      = errors.New("pin duplicate")
	ErrInvalidIterations = errors.New("invalid iterations")

	errNotImplemented = errors.New("not implemented")
)

// 网格与子步进上限。
const (
	MaxVertices   = 4096
	MaxSubsteps   = 4
	SubstepRate   = 120.0
	MinIterations = 1
	MaxIterations = 8

	gravity             = 9.8
	substepDuration     = 1.0 / SubstepRate
	defaultIterations   = 4
	degenerateEpsilon   = 1e-12
	collisionEpsilon    = 1e-9
	constraintStiffness = 1.0
)

// Vec3 是三维坐标。
type Vec3 struct {
	X float64
	Y float64
	Z float64
}

// Sphere 是球面碰撞体。
type Sphere struct {
	Center Vec3
	Radius float64
}

// Stats 描述一次 Step 的执行情况。
type Stats struct {
	Substeps   int
	Dropped    float64
	Iterations int
	Pinned     int
}

type constraintKind uint8

const (
	structuralConstraint constraintKind = iota
	shearConstraint
	bendingConstraint
)

type distanceConstraint struct {
	a    int
	b    int
	rest float64
	kind constraintKind
}

// ClothMesh 是质点弹簧网格。
type ClothMesh struct {
	mu      sync.RWMutex
	width   int
	height  int
	spacing float64
	pins    map[int]Vec3
	pos     []Vec3
	vel     []Vec3
	rest    []Vec3
	cons    []distanceConstraint
	coll    Sphere
	iters   int
}

// NewCloth 创建 w×h 的网格。
func NewCloth(w, h int, spacing float64) *ClothMesh {
	if w <= 0 || h <= 0 || spacing <= 0 || !isFinite(spacing) {
		return nil
	}
	if w > MaxVertices/h {
		return nil
	}
	maxCoordinate := float64(maxInt(w, h)-1) * spacing
	if !isFinite(maxCoordinate) {
		return nil
	}

	count := w * h
	rest := make([]Vec3, count)
	for r := 0; r < h; r++ {
		for col := 0; col < w; col++ {
			rest[r*w+col] = Vec3{
				X: float64(col) * spacing,
				Y: float64(r) * spacing,
				Z: 0,
			}
		}
	}

	c := &ClothMesh{
		width:   w,
		height:  h,
		spacing: spacing,
		pins:    make(map[int]Vec3),
		pos:     append([]Vec3(nil), rest...),
		vel:     make([]Vec3, count),
		rest:    rest,
	}
	c.buildConstraints()
	return c
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func finiteVec(v Vec3) bool {
	return isFinite(v.X) && isFinite(v.Y) && isFinite(v.Z)
}

func vecLength(v Vec3) float64 {
	return math.Hypot(math.Hypot(v.X, v.Y), v.Z)
}

func (c *ClothMesh) buildConstraints() {
	w, h := c.width, c.height

	// 结构约束：先水平相邻，再垂直相邻。
	for r := 0; r < h; r++ {
		for col := 0; col+1 < w; col++ {
			c.addConstraint(r*w+col, r*w+col+1, c.spacing, structuralConstraint)
		}
	}
	for r := 0; r+1 < h; r++ {
		for col := 0; col < w; col++ {
			c.addConstraint(r*w+col, (r+1)*w+col, c.spacing, structuralConstraint)
		}
	}

	// 剪切约束：每个网格单元的两条对角线。
	for r := 0; r+1 < h; r++ {
		for col := 0; col+1 < w; col++ {
			topLeft := r*w + col
			topRight := topLeft + 1
			bottomLeft := topLeft + w
			bottomRight := bottomLeft + 1
			c.addConstraint(topLeft, bottomRight, math.Hypot(c.spacing, c.spacing), shearConstraint)
			c.addConstraint(topRight, bottomLeft, math.Hypot(c.spacing, c.spacing), shearConstraint)
		}
	}

	// 弯曲约束：隔一个顶点的水平与垂直对。
	for r := 0; r < h; r++ {
		for col := 0; col+2 < w; col++ {
			c.addConstraint(r*w+col, r*w+col+2, 2*c.spacing, bendingConstraint)
		}
	}
	for r := 0; r+2 < h; r++ {
		for col := 0; col < w; col++ {
			c.addConstraint(r*w+col, (r+2)*w+col, 2*c.spacing, bendingConstraint)
		}
	}
}

func (c *ClothMesh) addConstraint(a, b int, rest float64, kind constraintKind) {
	c.cons = append(c.cons, distanceConstraint{a: a, b: b, rest: rest, kind: kind})
}

// VertexCount 返回顶点数。
func (c *ClothMesh) VertexCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.pos)
}

// Positions 返回顶点位置快照。
func (c *ClothMesh) Positions() []Vec3 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Vec3, len(c.pos))
	copy(out, c.pos)
	return out
}

// Velocities 返回顶点速度快照。
func (c *ClothMesh) Velocities() []Vec3 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Vec3, len(c.vel))
	copy(out, c.vel)
	return out
}

// AddPin 钉扎指定顶点。
func (c *ClothMesh) AddPin(idx int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if idx < 0 || idx >= len(c.pos) {
		return ErrIndexOutOfRange
	}
	if _, ok := c.pins[idx]; ok {
		return ErrPinDuplicate
	}
	c.pins[idx] = c.pos[idx]
	return nil
}

// IsPinned 报告顶点是否被钉扎。
func (c *ClothMesh) IsPinned(idx int) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.pins[idx]
	return ok
}

// PinCount 返回钉扎顶点数量。
func (c *ClothMesh) PinCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.pins)
}

// SetCollider 设置球面碰撞体。
func (c *ClothMesh) SetCollider(s Sphere) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.Radius <= 0 || !isFinite(s.Radius) || !finiteVec(s.Center) {
		c.coll = Sphere{}
		return
	}
	c.coll = s
}

// Constrain 执行指定迭代次数的约束投影。
func (c *ClothMesh) Constrain(iters int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	iters = clampIterations(iters)
	c.iters = iters
	c.constrainLocked(iters)
}

func clampIterations(iters int) int {
	if iters < MinIterations {
		return MinIterations
	}
	if iters > MaxIterations {
		return MaxIterations
	}
	return iters
}

func (c *ClothMesh) constrainLocked(iters int) {
	if iters <= 0 || len(c.pos) == 0 {
		return
	}
	for iter := 0; iter < iters; iter++ {
		for i := range c.cons {
			c.solveConstraint(&c.cons[i])
		}
		c.applyPinsLocked()
	}
}

func (c *ClothMesh) solveConstraint(con *distanceConstraint) {
	if con.a < 0 || con.a >= len(c.pos) || con.b < 0 || con.b >= len(c.pos) {
		return
	}
	if !isFinite(con.rest) {
		return
	}
	_, pinnedA := c.pins[con.a]
	_, pinnedB := c.pins[con.b]
	if pinnedA && pinnedB {
		return
	}

	a := c.pos[con.a]
	b := c.pos[con.b]
	delta := Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	if !finiteVec(delta) {
		return
	}
	length := vecLength(delta)
	if !isFinite(length) || length <= degenerateEpsilon {
		return
	}

	errorValue := length - con.rest
	if math.Abs(errorValue) <= degenerateEpsilon {
		return
	}
	correction := constraintStiffness * errorValue / length
	if !isFinite(correction) {
		return
	}

	oldA, oldB := c.pos[con.a], c.pos[con.b]
	switch {
	case pinnedA:
		c.pos[con.b] = Vec3{
			X: b.X - delta.X*correction,
			Y: b.Y - delta.Y*correction,
			Z: b.Z - delta.Z*correction,
		}
	case pinnedB:
		c.pos[con.a] = Vec3{
			X: a.X + delta.X*correction,
			Y: a.Y + delta.Y*correction,
			Z: a.Z + delta.Z*correction,
		}
	default:
		half := 0.5 * correction
		c.pos[con.a] = Vec3{
			X: a.X + delta.X*half,
			Y: a.Y + delta.Y*half,
			Z: a.Z + delta.Z*half,
		}
		c.pos[con.b] = Vec3{
			X: b.X - delta.X*half,
			Y: b.Y - delta.Y*half,
			Z: b.Z - delta.Z*half,
		}
	}
	if !finiteVec(c.pos[con.a]) {
		c.pos[con.a] = oldA
	}
	if !finiteVec(c.pos[con.b]) {
		c.pos[con.b] = oldB
	}
}

func (c *ClothMesh) applyPinsLocked() {
	for idx, pinnedPos := range c.pins {
		if idx >= 0 && idx < len(c.pos) {
			c.pos[idx] = pinnedPos
			if idx < len(c.vel) {
				c.vel[idx] = Vec3{}
			}
		}
	}
}

// Iterations 返回最近一次约束投影的实际迭代次数。
func (c *ClothMesh) Iterations() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.iters
}

// Step 推进一个时间步。
func (c *ClothMesh) Step(dt float64) Stats {
	c.mu.Lock()
	defer c.mu.Unlock()

	substeps, dropped := substepPlan(dt)
	stats := Stats{
		Substeps: substeps,
		Dropped:  dropped,
		Pinned:   len(c.pins),
	}
	if substeps == 0 {
		c.applyPinsLocked()
		return stats
	}

	iters := clampIterations(defaultIterations)
	c.iters = iters
	stats.Iterations = iters

	previous := make([]Vec3, len(c.pos))
	for s := 0; s < substeps; s++ {
		copy(previous, c.pos)

		for i := range c.pos {
			if _, ok := c.pins[i]; ok {
				c.pos[i] = c.pins[i]
				c.vel[i] = Vec3{}
				continue
			}

			v := c.vel[i]
			if !finiteVec(v) {
				v = Vec3{}
			}
			v.Z -= gravity * substepDuration
			if !isFinite(v.Z) {
				v.Z = 0
			}
			c.vel[i] = v

			next := Vec3{
				X: c.pos[i].X + v.X*substepDuration,
				Y: c.pos[i].Y + v.Y*substepDuration,
				Z: c.pos[i].Z + v.Z*substepDuration,
			}
			if !finiteVec(next) {
				next = previous[i]
			}
			c.pos[i] = next
		}

		c.constrainLocked(iters)
		c.applyPinsLocked()
		c.collideLocked()
		c.applyPinsLocked()

		inverseStep := 1.0 / substepDuration
		for i := range c.pos {
			if _, ok := c.pins[i]; ok {
				c.pos[i] = c.pins[i]
				c.vel[i] = Vec3{}
				continue
			}
			v := Vec3{
				X: (c.pos[i].X - previous[i].X) * inverseStep,
				Y: (c.pos[i].Y - previous[i].Y) * inverseStep,
				Z: (c.pos[i].Z - previous[i].Z) * inverseStep,
			}
			if !finiteVec(v) {
				v = Vec3{}
			}
			c.vel[i] = v
		}
	}

	return stats
}

func substepPlan(dt float64) (int, float64) {
	if !isFinite(dt) || dt <= 0 {
		return 0, 0
	}
	ticks := dt * SubstepRate
	if math.IsInf(ticks, 1) {
		ticks = math.MaxFloat64
	}
	rounded := math.Round(ticks)
	if rounded < 1 {
		return 0, 0
	}
	if rounded <= MaxSubsteps {
		return int(rounded), 0
	}
	dropped := (rounded - MaxSubsteps) / SubstepRate
	if !isFinite(dropped) {
		dropped = math.MaxFloat64
	}
	return MaxSubsteps, dropped
}

func (c *ClothMesh) collideLocked() {
	if c.coll.Radius <= 0 {
		return
	}
	center := c.coll.Center
	radius := c.coll.Radius
	for i := range c.pos {
		if _, ok := c.pins[i]; ok {
			continue
		}
		p := c.pos[i]
		delta := Vec3{X: p.X - center.X, Y: p.Y - center.Y, Z: p.Z - center.Z}
		if !finiteVec(delta) {
			continue
		}
		dist := vecLength(delta)
		if !isFinite(dist) || dist+1e-12 >= radius {
			continue
		}
		if dist <= collisionEpsilon {
			delta = Vec3{Z: 1}
			dist = 1
		}
		scale := radius / dist
		corrected := Vec3{
			X: center.X + delta.X*scale,
			Y: center.Y + delta.Y*scale,
			Z: center.Z + delta.Z*scale,
		}
		if finiteVec(corrected) {
			c.pos[i] = corrected
		}
	}
}

// ApplyImpulse 给顶点叠加速度增量。
func (c *ClothMesh) ApplyImpulse(idx int, v Vec3) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if idx < 0 || idx >= len(c.vel) {
		return ErrIndexOutOfRange
	}
	current := c.vel[idx]
	if !finiteVec(current) {
		current = Vec3{}
	}
	c.vel[idx] = Vec3{
		X: addFinite(current.X, v.X),
		Y: addFinite(current.Y, v.Y),
		Z: addFinite(current.Z, v.Z),
	}
	return nil
}

func addFinite(a, b float64) float64 {
	if !isFinite(b) {
		return a
	}
	sum := a + b
	if !isFinite(sum) {
		return a
	}
	return sum
}

// Reset 恢复初始网格。
func (c *ClothMesh) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	copy(c.pos, c.rest)
	for i := range c.vel {
		c.vel[i] = Vec3{}
	}
	c.iters = 0
}

// ConstraintCount 返回距离约束总数。
func (c *ClothMesh) ConstraintCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.cons)
}

// ConstraintIDs 返回按升序排列的约束 ID。
func (c *ClothMesh) ConstraintIDs() []int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	ids := make([]int, len(c.cons))
	for i := range ids {
		ids[i] = i
	}
	return ids
}
