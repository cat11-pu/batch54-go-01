package task

import (
	"errors"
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

// ClothMesh 是质点弹簧网格。
type ClothMesh struct {
	mu      sync.RWMutex
	width   int
	height  int
	spacing float64
	pins    map[int]Vec3
	pos     []Vec3
	vel     []Vec3
	coll    Sphere
	iters   int
}

// NewCloth 创建 w×h 的网格。
func NewCloth(w, h int, spacing float64) *ClothMesh {
	return &ClothMesh{
		width:   w,
		height:  h,
		spacing: spacing,
		pins:    make(map[int]Vec3),
	}
}

// VertexCount 返回顶点数。
func (c *ClothMesh) VertexCount() int {
	return 0
}

// Positions 返回顶点位置快照。
func (c *ClothMesh) Positions() []Vec3 {
	return nil
}

// Velocities 返回顶点速度快照。
func (c *ClothMesh) Velocities() []Vec3 {
	return nil
}

// AddPin 钉扎指定顶点。
func (c *ClothMesh) AddPin(idx int) error {
	return errNotImplemented
}

// IsPinned 报告顶点是否被钉扎。
func (c *ClothMesh) IsPinned(idx int) bool {
	return false
}

// PinCount 返回钉扎顶点数量。
func (c *ClothMesh) PinCount() int {
	return 0
}

// SetCollider 设置球面碰撞体。
func (c *ClothMesh) SetCollider(s Sphere) {
}

// Constrain 执行指定迭代次数的约束投影。
func (c *ClothMesh) Constrain(iters int) {
}

// Iterations 返回最近一次约束投影的实际迭代次数。
func (c *ClothMesh) Iterations() int {
	return 0
}

// Step 推进一个时间步。
func (c *ClothMesh) Step(dt float64) Stats {
	return Stats{}
}

// ApplyImpulse 给顶点叠加速度增量。
func (c *ClothMesh) ApplyImpulse(idx int, v Vec3) error {
	return errNotImplemented
}

// Reset 恢复初始网格。
func (c *ClothMesh) Reset() {
}

// ConstraintCount 返回距离约束总数。
func (c *ClothMesh) ConstraintCount() int {
	return 0
}

// ConstraintIDs 返回按升序排列的约束 ID。
func (c *ClothMesh) ConstraintIDs() []int {
	return nil
}
