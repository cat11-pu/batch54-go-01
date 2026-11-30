package task

import (
	"errors"
	"sync"
)

// 对外错误码。
var (
	ErrKernelSize = errors.New("invalid kernel size")
	ErrSize       = errors.New("invalid surface size")

	errNotImplemented = errors.New("not implemented")
)

// 采样与模糊常量。
const (
	MaxKernelSamples  = 64
	MaxPixels         = 1 << 22
	MaxBlurRadius     = 9
	DefaultSigma      = 1.0
	DefaultDepthSigma = 0.02
	GoldenAngle       = 2.399963
	DepthEpsilon      = 1e-4
	FarDepthThreshold = 0.9999
	ZeroNormalLength  = 1e-6
)

// Vec2 是屏幕坐标。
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

// AoConfig 是采样器配置。
type AoConfig struct {
	Width  int
	Height int
	FovY   float64
	Near   float64
	Far    float64
	Radius float64
}

// KernelStats 描述采样器状态。
type KernelStats struct {
	KernelSize int
	Samples    int
	BlurRadius int
	Rejected   int
}

// AoKernel 是半球核遮蔽采样器。
type AoKernel struct {
	mu         sync.RWMutex
	cfg        AoConfig
	w          int
	h          int
	near       float64
	far        float64
	kernel     []Vec3
	ao         []float64
	lastDepth  []float32
	blurRadius int
	sigma      float64
	depthSigma float64
	samples    int
	rejected   int
}

// NewAoKernel 创建采样器。
func NewAoKernel(cfg AoConfig) *AoKernel {
	return &AoKernel{cfg: cfg}
}

// BuildKernel 生成半球采样核。
func (k *AoKernel) BuildKernel(n int, seed uint64) error {
	return errNotImplemented
}

// KernelSize 返回采样核大小。
func (k *AoKernel) KernelSize() int {
	return 0
}

// KernelAt 返回第 i 个核向量。
func (k *AoKernel) KernelAt(i int) Vec3 {
	return Vec3{}
}

// Sample 估计 uv 处像素的遮蔽率。
func (k *AoKernel) Sample(depth []float32, normal []Vec3, uv Vec2) float64 {
	return 0
}

// Occlusion 把当前遮蔽率按半径放大并钳制。
func (k *AoKernel) Occlusion(radius float64) float64 {
	return 0
}

// RadiusScale 返回投影半径缩放系数。
func (k *AoKernel) RadiusScale() float64 {
	return 0
}

// Blur 对遮蔽图做保边模糊。
func (k *AoKernel) Blur(kernel int, sigma, depthSigma float64) {
}

// BlurRadius 返回最近一次模糊的核半径。
func (k *AoKernel) BlurRadius() int {
	return 0
}

// SetProjection 更新近远平面。
func (k *AoKernel) SetProjection(near, far float64) {
}

// SetSize 设置表面像素分辨率。
func (k *AoKernel) SetSize(w, h int) error {
	return errNotImplemented
}

// Dims 返回表面分辨率。
func (k *AoKernel) Dims() (int, int) {
	return 0, 0
}

// Reset 清空采样核与遮蔽图。
func (k *AoKernel) Reset() {
}

// Stats 返回采样器状态。
func (k *AoKernel) Stats() KernelStats {
	return KernelStats{}
}
