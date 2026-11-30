package task

import (
	"errors"
	"sync"
)

// 对外错误码。
var (
	ErrVolumeSize  = errors.New("invalid volume size")
	ErrFroxelRange = errors.New("froxel index out of range")
	ErrLightBudget = errors.New("light injection budget exceeded")

	errNotImplemented = errors.New("not implemented")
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

// FroxelVolume 是逐光源注入的体积雾网格。
type FroxelVolume struct {
	mu            sync.RWMutex
	cfg           FroxelConfig
	w             int
	h             int
	d             int
	near          float64
	far           float64
	scatter       []Color
	extinction    []float64
	integrated    []Color
	frame         uint64
	historyWeight float64
	prevView      Matrix
	lights        int
	clipped       int
}

// NewFroxelVolume 创建体积。
func NewFroxelVolume(cfg FroxelConfig) *FroxelVolume {
	return &FroxelVolume{cfg: cfg}
}

// Resize 重建体积尺寸。
func (v *FroxelVolume) Resize(w, h, d int) error {
	return errNotImplemented
}

// Dims 返回体积三维尺寸。
func (v *FroxelVolume) Dims() (int, int, int) {
	return 0, 0, 0
}

// SliceOf 返回深度所归属的切片索引。
func (v *FroxelVolume) SliceOf(z float64) int {
	return 0
}

// SliceBoundary 返回第 i 个切片边界的世界深度。
func (v *FroxelVolume) SliceBoundary(i int) float64 {
	return 0
}

// Inject 把光源注入指定 froxel。
func (v *FroxelVolume) Inject(l Light, froxel int) error {
	return errNotImplemented
}

// Scatter 返回 froxel 的散射颜色。
func (v *FroxelVolume) Scatter(froxel int) Color {
	return Color{}
}

// Density 返回 froxel 的消光系数。
func (v *FroxelVolume) Density(froxel int) float64 {
	return 0
}

// InjectCount 返回当前帧已注入的光源数。
func (v *FroxelVolume) InjectCount() int {
	return 0
}

// Integrate 沿深度切片做前向积分。
func (v *FroxelVolume) Integrate(step float64) Stats {
	return Stats{}
}

// Sample 返回世界点处的雾颜色。
func (v *FroxelVolume) Sample(world Vec3) Color {
	return Color{}
}

// Commit 提交当前帧并推进帧号。
func (v *FroxelVolume) Commit(frame uint64) {
}

// Frame 返回最近一次提交的帧号。
func (v *FroxelVolume) Frame() uint64 {
	return 0
}

// Reproject 用上一帧视图矩阵做历史重投影。
func (v *FroxelVolume) Reproject(prevView, view Matrix) bool {
	return false
}

// HistoryWeight 返回当前历史权重。
func (v *FroxelVolume) HistoryWeight() float64 {
	return 0
}
