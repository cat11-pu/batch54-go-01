package task

import (
	"errors"
	"math"
	"sync"
)

// 对外错误码。
var (
	ErrVolumeSize  = errors.New("invalid volume size")
	ErrFroxelRange = errors.New("froxel index out of range")
	ErrLightBudget = errors.New("light injection budget exceeded")
)

// 体素上限与积分常量。
const (
	MaxFroxelWidth  = 160
	MaxFroxelHeight = 90
	MaxFroxelDepth  = 64
	MaxInjections   = 256
	MaxHistory      = 0.9
	MatrixEpsilon   = 1e-6
)

// Vec3 是三维坐标。
type Vec3 struct {
	X float64
	Y float64
	Z float64
}

// Color 是线性颜色，A 分量承载不透明度。
type Color struct {
	R float64
	G float64
	B float64
	A float64
}

// Light 是一次散射注入。
type Light struct {
	Position  Vec3
	Color     Color
	Radius    float64
	Intensity float64
	Density   float64
}

// Matrix 是 4×4 视图矩阵，按行主序存放。
type Matrix [16]float64

// Stats 描述一次积分的结果。
type Stats struct {
	Froxels int
	Lights  int
	Slices  int
	Clipped int
}

// FroxelConfig 是体积配置。
type FroxelConfig struct {
	Width  int
	Height int
	Depth  int
	Near   float64
	Far    float64
}

type froxelBuffer struct {
	scatter    []Color
	extinction []float64
	integrated []Color
}

// FroxelVolume 是逐光源注入的体积雾网格。
type FroxelVolume struct {
	mu            sync.RWMutex
	cfg           FroxelConfig
	w             int
	h             int
	d             int
	near          float64
	far           float64
	current       froxelBuffer
	committed     froxelBuffer
	integratedOK  bool
	frame         uint64
	historyWeight float64
	prevView      Matrix
	lights        int
	clipped       int
}

// NewFroxelVolume 创建体积。
func NewFroxelVolume(cfg FroxelConfig) *FroxelVolume {
	w, h, d := normalizeDims(cfg.Width, cfg.Height, cfg.Depth)
	near, far := normalizeDepth(cfg.Near, cfg.Far)
	v := &FroxelVolume{
		cfg:  FroxelConfig{Width: w, Height: h, Depth: d, Near: near, Far: far},
		w:    w,
		h:    h,
		d:    d,
		near: near,
		far:  far,
	}
	v.current = newFroxelBuffer(w, h, d)
	v.committed = newFroxelBuffer(w, h, d)
	return v
}

// Resize 重建体积尺寸。
func (v *FroxelVolume) Resize(w, h, d int) error {
	if w <= 0 || h <= 0 || d <= 0 ||
		w > MaxFroxelWidth || h > MaxFroxelHeight || d > MaxFroxelDepth {
		return ErrVolumeSize
	}
	next := newFroxelBuffer(w, h, d)
	old := newFroxelBuffer(w, h, d)

	v.mu.Lock()
	defer v.mu.Unlock()
	v.w, v.h, v.d = w, h, d
	v.current = next
	v.committed = old
	v.cfg.Width, v.cfg.Height, v.cfg.Depth = w, h, d
	v.integratedOK = false
	v.lights = 0
	v.clipped = 0
	v.historyWeight = 0
	v.prevView = Matrix{}
	return nil
}

// Dims 返回体积三维尺寸。
func (v *FroxelVolume) Dims() (int, int, int) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.w, v.h, v.d
}

// SliceOf 返回深度所归属的切片索引。
func (v *FroxelVolume) SliceOf(z float64) int {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return sliceOfDepth(z, v.near, v.far, v.d)
}

// SliceBoundary 返回第 i 个切片边界的世界深度。
func (v *FroxelVolume) SliceBoundary(i int) float64 {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return sliceBoundary(i, v.near, v.far, v.d)
}

// Inject 把光源注入指定 froxel。
func (v *FroxelVolume) Inject(l Light, froxel int) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if froxel < 0 || froxel >= len(v.current.scatter) {
		return ErrFroxelRange
	}
	if v.lights >= MaxInjections {
		v.clipped++
		return ErrLightBudget
	}

	c := &v.current.scatter[froxel]
	c.R += l.Color.R * l.Intensity
	c.G += l.Color.G * l.Intensity
	c.B += l.Color.B * l.Intensity
	c.A += l.Color.A * l.Intensity
	v.current.extinction[froxel] += l.Density
	v.lights++
	return nil
}

// Scatter 返回 froxel 的散射颜色。
func (v *FroxelVolume) Scatter(froxel int) Color {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if froxel < 0 || froxel >= len(v.current.scatter) {
		return Color{}
	}
	return v.current.scatter[froxel]
}

// Density 返回 froxel 的消光系数。
func (v *FroxelVolume) Density(froxel int) float64 {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if froxel < 0 || froxel >= len(v.current.extinction) {
		return 0
	}
	return v.current.extinction[froxel]
}

// InjectCount 返回当前帧已注入的光源数。
func (v *FroxelVolume) InjectCount() int {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.lights
}

// Integrate 沿深度切片做前向积分。
func (v *FroxelVolume) Integrate(step float64) Stats {
	if step <= 0 || math.IsNaN(step) {
		return Stats{}
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	if v.d <= 0 || v.w <= 0 || v.h <= 0 {
		return Stats{}
	}

	transmission := 1.0
	accumulated := Color{}
	slices := len(v.current.integrated)
	for z := 0; z < v.d; z++ {
		var scatter Color
		extinction := 0.0
		begin := z * v.h * v.w
		end := begin + v.h*v.w
		for i := begin; i < end; i++ {
			scatter.R += v.current.scatter[i].R
			scatter.G += v.current.scatter[i].G
			scatter.B += v.current.scatter[i].B
			extinction += v.current.extinction[i]
		}

		var contribution Color
		if extinction == 0 {
			contribution.R = scatter.R * step
			contribution.G = scatter.G * step
			contribution.B = scatter.B * step
		} else {
			factor := (1 - math.Exp(-extinction*step)) / extinction
			contribution.R = scatter.R * factor
			contribution.G = scatter.G * factor
			contribution.B = scatter.B * factor
		}

		accumulated.R += contribution.R * transmission
		accumulated.G += contribution.G * transmission
		accumulated.B += contribution.B * transmission
		transmission *= math.Exp(-extinction * step)

		if z < slices {
			v.current.integrated[z] = Color{
				R: accumulated.R,
				G: accumulated.G,
				B: accumulated.B,
				A: 1 - transmission,
			}
		}
	}
	v.integratedOK = true
	return Stats{
		Froxels: len(v.current.scatter),
		Lights:  v.lights,
		Slices:  v.d,
		Clipped: v.clipped,
	}
}

// Sample 返回世界点处的雾颜色。
func (v *FroxelVolume) Sample(world Vec3) Color {
	v.mu.RLock()
	defer v.mu.RUnlock()
	i := sliceOfDepth(world.Z, v.near, v.far, v.d)
	buf := &v.current
	if !v.integratedOK {
		buf = &v.committed
	}
	if i < 0 || i >= len(buf.integrated) {
		return Color{}
	}
	return buf.integrated[i]
}

// Commit 提交当前帧并推进帧号。
func (v *FroxelVolume) Commit(frame uint64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.committed, v.current = v.current, v.committed
	resetFroxelBuffer(&v.current)
	v.integratedOK = false
	v.frame = frame
	v.lights = 0
	v.clipped = 0
}

// Frame 返回最近一次提交的帧号。
func (v *FroxelVolume) Frame() uint64 {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.frame
}

// Reproject 用上一帧视图矩阵做历史重投影。
func (v *FroxelVolume) Reproject(prevView, view Matrix) bool {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.prevView = view
	if matricesClose(prevView, view) {
		v.historyWeight = MaxHistory
		return true
	}
	if frustumsOverlap(prevView, view, v.near, v.far, v.w, v.h) {
		v.historyWeight = MaxHistory
		return true
	}
	v.historyWeight = 0
	return false
}

// HistoryWeight 返回当前历史权重。
func (v *FroxelVolume) HistoryWeight() float64 {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.historyWeight
}

func normalizeDims(w, h, d int) (int, int, int) {
	if w <= 0 {
		w = MaxFroxelWidth
	}
	if h <= 0 {
		h = MaxFroxelHeight
	}
	if d <= 0 {
		d = MaxFroxelDepth
	}
	if w > MaxFroxelWidth {
		w = MaxFroxelWidth
	}
	if h > MaxFroxelHeight {
		h = MaxFroxelHeight
	}
	if d > MaxFroxelDepth {
		d = MaxFroxelDepth
	}
	return w, h, d
}

func normalizeDepth(near, far float64) (float64, float64) {
	if near <= 0 || math.IsNaN(near) || math.IsInf(near, 0) {
		near = 1
	}
	if far <= near || math.IsNaN(far) || math.IsInf(far, 0) {
		far = 256
		if far <= near {
			far = near * 256
		}
	}
	return near, far
}

func newFroxelBuffer(w, h, d int) froxelBuffer {
	n := w * h * d
	return froxelBuffer{
		scatter:    make([]Color, n),
		extinction: make([]float64, n),
		integrated: make([]Color, d),
	}
}

func resetFroxelBuffer(b *froxelBuffer) {
	for i := range b.scatter {
		b.scatter[i] = Color{}
	}
	for i := range b.extinction {
		b.extinction[i] = 0
	}
	for i := range b.integrated {
		b.integrated[i] = Color{}
	}
}

func sliceOfDepth(z, near, far float64, d int) int {
	if d <= 0 || math.IsNaN(z) {
		return 0
	}
	if z < near {
		return 0
	}
	if z >= far {
		if d == 0 {
			return 0
		}
		return d - 1
	}

	lo, hi := 0, d
	for lo < hi {
		mid := lo + (hi-lo)/2
		if sliceBoundary(mid, near, far, d) < z {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	i := lo - 1
	if i < 0 {
		return 0
	}
	if i >= d {
		return d - 1
	}
	return i
}

func sliceBoundary(i int, near, far float64, d int) float64 {
	if d <= 0 {
		return near
	}
	if i <= 0 {
		return near
	}
	if i >= d {
		return far
	}
	if near == far {
		return near
	}
	t := float64(i) / float64(d)
	return near * math.Pow(far/near, t)
}

func matricesClose(a, b Matrix) bool {
	for i := range a {
		if math.IsNaN(a[i]) || math.IsNaN(b[i]) {
			return false
		}
		if math.Abs(a[i]-b[i]) > MatrixEpsilon {
			return false
		}
	}
	return true
}

func frustumsOverlap(a, b Matrix, near, far float64, w, h int) bool {
	invA, okA := inverseMatrix(a)
	invB, okB := inverseMatrix(b)
	if !okA || !okB {
		return false
	}
	aspect := 1.0
	if w > 0 && h > 0 {
		aspect = float64(w) / float64(h)
	}
	for _, sign := range []float64{1, -1} {
		boxA := matrixFrustumBox(invA, near, far, aspect, sign)
		boxB := matrixFrustumBox(invB, near, far, aspect, sign)
		if boxesOverlap(boxA, boxB) {
			return true
		}
	}
	return false
}

type aabb struct {
	minX, minY, minZ float64
	maxX, maxY, maxZ float64
}

func matrixFrustumBox(inv Matrix, near, far, aspect, sign float64) aabb {
	tanHalfFOV := math.Tan(math.Pi / 6)
	box := aabb{
		minX: math.Inf(1),
		minY: math.Inf(1),
		minZ: math.Inf(1),
		maxX: math.Inf(-1),
		maxY: math.Inf(-1),
		maxZ: math.Inf(-1),
	}
	for _, z := range []float64{near, far} {
		halfH := z * tanHalfFOV
		halfW := halfH * aspect
		for _, x := range []float64{-halfW, halfW} {
			for _, y := range []float64{-halfH, halfH} {
				p := transformPoint(inv, Vec3{X: x, Y: y, Z: z * sign})
				if p.X < box.minX {
					box.minX = p.X
				}
				if p.Y < box.minY {
					box.minY = p.Y
				}
				if p.Z < box.minZ {
					box.minZ = p.Z
				}
				if p.X > box.maxX {
					box.maxX = p.X
				}
				if p.Y > box.maxY {
					box.maxY = p.Y
				}
				if p.Z > box.maxZ {
					box.maxZ = p.Z
				}
			}
		}
	}
	return box
}

func boxesOverlap(a, b aabb) bool {
	return a.minX <= b.maxX && b.minX <= a.maxX &&
		a.minY <= b.maxY && b.minY <= a.maxY &&
		a.minZ <= b.maxZ && b.minZ <= a.maxZ
}

func transformPoint(m Matrix, p Vec3) Vec3 {
	return Vec3{
		X: m[0]*p.X + m[1]*p.Y + m[2]*p.Z + m[3],
		Y: m[4]*p.X + m[5]*p.Y + m[6]*p.Z + m[7],
		Z: m[8]*p.X + m[9]*p.Y + m[10]*p.Z + m[11],
	}
}

func inverseMatrix(m Matrix) (Matrix, bool) {
	var a [4][8]float64
	for row := 0; row < 4; row++ {
		for col := 0; col < 4; col++ {
			a[row][col] = m[row*4+col]
		}
		a[row][4+row] = 1
	}

	for col := 0; col < 4; col++ {
		pivot := col
		for row := col + 1; row < 4; row++ {
			if math.Abs(a[row][col]) > math.Abs(a[pivot][col]) {
				pivot = row
			}
		}
		if math.Abs(a[pivot][col]) <= 1e-12 {
			return Matrix{}, false
		}
		if pivot != col {
			a[col], a[pivot] = a[pivot], a[col]
		}

		scale := a[col][col]
		for j := 0; j < 8; j++ {
			a[col][j] /= scale
		}
		for row := 0; row < 4; row++ {
			if row == col {
				continue
			}
			factor := a[row][col]
			for j := 0; j < 8; j++ {
				a[row][j] -= factor * a[col][j]
			}
		}
	}

	var out Matrix
	for row := 0; row < 4; row++ {
		for col := 0; col < 4; col++ {
			out[row*4+col] = a[row][4+col]
		}
	}
	return out, true
}
