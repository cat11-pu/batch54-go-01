package task

import (
	"errors"
	"math"
	"sync"
)

// 对外错误码。
var (
	ErrInvalidBudget     = errors.New("invalid tap budget")
	ErrTapBudget         = errors.New("tap budget exceeded")
	ErrInvalidProjection = errors.New("invalid projection")
)

// 采样与深度常量。
const (
	MaxTaps          = 48
	DefaultThickness = 0.5
	MinThickness     = 1e-3
	FarDepthEpsilon  = 1e-9
)

// Vec2 是屏幕空间坐标。
type Vec2 struct {
	X float64
	Y float64
}

// Vec3 是三维坐标。
type Vec3 struct {
	X float64
	Y float64
	Z float64
}

// Color 是线性颜色。
type Color struct {
	R float64
	G float64
	B float64
	A float64
}

// PyramidLevel 是一级保守深度金字塔。
type PyramidLevel struct {
	Width    int
	Height   int
	MinDepth []float32
	MaxDepth []float32
}

// Hit 描述一次屏幕空间步进的结果。
type Hit struct {
	Hit       bool
	UV        Vec2
	Depth     float64
	BackDepth float64
	Gen       uint64
}

// CubemapSample 是预过滤立方体的采样结果。
type CubemapSample struct {
	Color Color
	Valid bool
}

// TracerConfig 是追踪器配置。
type TracerConfig struct {
	Width     int
	Height    int
	MaxTaps   int
	Thickness float64
	Near      float64
	Far       float64
}

// ReflectionRay 是水面屏幕空间反射追踪器。
type ReflectionRay struct {
	mu        sync.RWMutex
	cfg       TracerConfig
	levels    []PyramidLevel
	gen       uint64
	thickness float64
	maxTaps   int
	taps      int
	cache     map[int]Vec2
}

// NewReflectionRay 创建追踪器。
func NewReflectionRay(cfg TracerConfig) *ReflectionRay {
	if !(cfg.Thickness > 0) {
		cfg.Thickness = DefaultThickness
	}
	if cfg.MaxTaps <= 0 || cfg.MaxTaps > MaxTaps {
		cfg.MaxTaps = MaxTaps
	}
	if !(cfg.Near > 0) || math.IsInf(cfg.Near, 0) || math.IsNaN(cfg.Near) {
		cfg.Near = 0.1
	}
	if !(cfg.Far > cfg.Near) || math.IsInf(cfg.Far, 0) || math.IsNaN(cfg.Far) {
		cfg.Far = 100
	}
	return &ReflectionRay{
		cfg:       cfg,
		thickness: cfg.Thickness,
		maxTaps:   cfg.MaxTaps,
		cache:     make(map[int]Vec2),
	}
}

// Trace 沿反射方向在屏幕空间步进。
func (r *ReflectionRay) Trace(origin, dir Vec3, maxDist float64) Hit {
	r.mu.RLock()
	levels := r.levels
	gen := r.gen
	thickness := r.thickness
	taps := r.maxTaps
	surfaceWidth := r.cfg.Width
	surfaceHeight := r.cfg.Height
	r.mu.RUnlock()

	if taps > MaxTaps {
		taps = MaxTaps
	}

	// The far plane contains sky, never solid geometry. A ray that starts on
	// it and stays parallel to the view plane must use the cubemap fallback.
	if origin.Z >= 1-FarDepthEpsilon && math.Abs(dir.Z) <= FarDepthEpsilon {
		r.setTaps(0)
		return Hit{}
	}

	if taps < 1 || len(levels) == 0 {
		r.setTaps(0)
		return Hit{}
	}

	level := levels[0]
	if level.Width <= 0 || level.Height <= 0 {
		r.setTaps(0)
		return Hit{}
	}

	step := maxDist / float64(taps)
	executed := 0
	var result Hit
	hit := false
	pixelKey := 0
	cacheCapacity := surfaceWidth * surfaceHeight
	if cacheCapacity <= 0 {
		cacheCapacity = level.Width * level.Height
	}

	for i := 1; i <= taps; i++ {
		if !r.generationIs(gen) {
			r.setTaps(executed)
			return Hit{}
		}

		executed = i
		t := float64(i) * step
		sample := Vec3{
			X: origin.X + dir.X*t,
			Y: origin.Y + dir.Y*t,
			Z: origin.Z + dir.Z*t,
		}
		if !inUnitRange(sample.X) || !inUnitRange(sample.Y) || !inUnitRange(sample.Z) {
			break
		}

		px := pixelIndex(sample.X, level.Width)
		py := pixelIndex(sample.Y, level.Height)
		blockRow := py / 2
		blockCol := px / 2
		blocksPerRow := (level.Width + 1) / 2
		blockIndex := blockRow*blocksPerRow + blockCol
		if blockIndex < 0 || blockIndex >= len(level.MinDepth) || blockIndex >= len(level.MaxDepth) {
			break
		}

		minDepth := float64(level.MinDepth[blockIndex])
		maxDepth := float64(level.MaxDepth[blockIndex])
		if sample.Z >= minDepth && sample.Z <= maxDepth+thickness {
			result = Hit{
				Hit:       true,
				UV:        Vec2{X: sample.X, Y: sample.Y},
				Depth:     sample.Z,
				BackDepth: maxDepth,
				Gen:       gen,
			}
			hit = true
			pixelKey = py*level.Width + px
			break
		}
	}

	r.mu.Lock()
	r.taps = executed
	if hit && r.gen == gen {
		r.storeCacheLocked(pixelKey, result.UV, cacheCapacity)
	}
	r.mu.Unlock()

	if hit && !r.generationIs(gen) {
		return Hit{}
	}
	if hit {
		return result
	}
	return Hit{}
}

// SetDepthPyramid 安装深度金字塔。
func (r *ReflectionRay) SetDepthPyramid(levels []PyramidLevel) {
	if !validPyramid(levels) {
		return
	}

	replacement := make([]PyramidLevel, len(levels))
	for i, level := range levels {
		replacement[i] = PyramidLevel{
			Width:    level.Width,
			Height:   level.Height,
			MinDepth: append([]float32(nil), level.MinDepth...),
			MaxDepth: append([]float32(nil), level.MaxDepth...),
		}
	}

	r.mu.Lock()
	r.levels = replacement
	r.gen++
	r.cache = make(map[int]Vec2)
	r.mu.Unlock()
}

// SetThickness 设置厚度阈值。
func (r *ReflectionRay) SetThickness(t float64) {
	if !(t > 0) {
		t = DefaultThickness
	}
	r.mu.Lock()
	r.thickness = t
	r.mu.Unlock()
}

// Thickness 返回当前厚度阈值。
func (r *ReflectionRay) Thickness() float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.thickness
}

// Validate 校验命中点的厚度是否可信。
func (r *ReflectionRay) Validate(h Hit) bool {
	if !h.Hit {
		return false
	}
	if !finite(h.Depth) || !finite(h.BackDepth) {
		return false
	}
	r.mu.RLock()
	thickness := r.thickness
	r.mu.RUnlock()
	return math.Abs(h.Depth-h.BackDepth) <= thickness
}

// Fallback 返回命中的回退颜色。
func (r *ReflectionRay) Fallback(h Hit, cube CubemapSample) Color {
	if h.Hit {
		return Color{}
	}
	if cube.Valid {
		return cube.Color
	}
	return Color{A: 1}
}

// Budget 设置每帧采样上限。
func (r *ReflectionRay) Budget(taps int) error {
	if taps < 1 {
		return ErrInvalidBudget
	}
	if taps > MaxTaps {
		return ErrTapBudget
	}
	r.mu.Lock()
	r.maxTaps = taps
	r.mu.Unlock()
	return nil
}

// Generation 返回当前金字塔代际。
func (r *ReflectionRay) Generation() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.gen
}

// SetProjection 更新投影参数。
func (r *ReflectionRay) SetProjection(near, far float64) error {
	if !(near > 0) || !(far > near) || !finite(near) || !finite(far) {
		return ErrInvalidProjection
	}
	r.mu.Lock()
	r.cfg.Near = near
	r.cfg.Far = far
	r.gen++
	r.cache = make(map[int]Vec2)
	r.mu.Unlock()
	return nil
}

// CacheSize 返回当前帧像素缓存条目数。
func (r *ReflectionRay) CacheSize() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.cache)
}

// Taps 返回最近一次步进执行的采样次数。
func (r *ReflectionRay) Taps() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.taps
}

// Invalidate 清空像素缓存。
func (r *ReflectionRay) Invalidate() {
	r.mu.Lock()
	r.cache = make(map[int]Vec2)
	r.mu.Unlock()
}

func (r *ReflectionRay) generationIs(gen uint64) bool {
	r.mu.RLock()
	current := r.gen
	r.mu.RUnlock()
	return current == gen
}

func (r *ReflectionRay) setTaps(taps int) {
	r.mu.Lock()
	r.taps = taps
	r.mu.Unlock()
}

func (r *ReflectionRay) storeCacheLocked(key int, uv Vec2, capacity int) {
	if capacity <= 0 || len(r.cache) >= capacity {
		return
	}
	r.cache[key] = uv
}

func inUnitRange(v float64) bool {
	return v >= 0 && v <= 1
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func pixelIndex(coord float64, size int) int {
	if size <= 1 {
		return 0
	}
	index := int(coord * float64(size))
	if index < 0 {
		return 0
	}
	if index >= size {
		return size - 1
	}
	return index
}

func validPyramid(levels []PyramidLevel) bool {
	for i, level := range levels {
		if level.Width <= 0 || level.Height <= 0 {
			return false
		}
		expected := ((level.Width + 1) / 2) * ((level.Height + 1) / 2)
		if len(level.MinDepth) != expected || len(level.MaxDepth) != expected {
			return false
		}
		if i == 0 {
			continue
		}
		prev := levels[i-1]
		if level.Width != (prev.Width+1)/2 || level.Height != (prev.Height+1)/2 {
			return false
		}
	}
	return true
}
