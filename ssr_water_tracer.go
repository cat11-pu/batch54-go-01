package task

import (
	"errors"
	"sync"
)

// 对外错误码。
var (
	ErrInvalidBudget     = errors.New("invalid tap budget")
	ErrTapBudget         = errors.New("tap budget exceeded")
	ErrInvalidProjection = errors.New("invalid projection")

	errNotImplemented = errors.New("not implemented")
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
	return &ReflectionRay{cfg: cfg}
}

// Trace 沿反射方向在屏幕空间步进。
func (r *ReflectionRay) Trace(origin, dir Vec3, maxDist float64) Hit {
	return Hit{}
}

// SetDepthPyramid 安装深度金字塔。
func (r *ReflectionRay) SetDepthPyramid(levels []PyramidLevel) {
}

// SetThickness 设置厚度阈值。
func (r *ReflectionRay) SetThickness(t float64) {
}

// Thickness 返回当前厚度阈值。
func (r *ReflectionRay) Thickness() float64 {
	return 0
}

// Validate 校验命中点的厚度是否可信。
func (r *ReflectionRay) Validate(h Hit) bool {
	return false
}

// Fallback 返回命中的回退颜色。
func (r *ReflectionRay) Fallback(h Hit, cube CubemapSample) Color {
	return Color{}
}

// Budget 设置每帧采样上限。
func (r *ReflectionRay) Budget(taps int) error {
	return errNotImplemented
}

// Generation 返回当前金字塔代际。
func (r *ReflectionRay) Generation() uint64 {
	return 0
}

// SetProjection 更新投影参数。
func (r *ReflectionRay) SetProjection(near, far float64) error {
	return errNotImplemented
}

// CacheSize 返回当前帧像素缓存条目数。
func (r *ReflectionRay) CacheSize() int {
	return 0
}

// Taps 返回最近一次步进执行的采样次数。
func (r *ReflectionRay) Taps() int {
	return 0
}

// Invalidate 清空像素缓存。
func (r *ReflectionRay) Invalidate() {
}
