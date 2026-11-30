package task

import (
	"errors"
	"math"
	"sync"
)

// 对外错误码。
var (
	ErrKernelSize = errors.New("invalid kernel size")
	ErrSize       = errors.New("invalid surface size")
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
	valid      []bool
	lastIndex  int
	blurRadius int
	sigma      float64
	depthSigma float64
	samples    int
	rejected   int
}

// NewAoKernel 创建采样器。
func NewAoKernel(cfg AoConfig) *AoKernel {
	if cfg.Width <= 0 {
		cfg.Width = 1
	}
	if cfg.Height <= 0 {
		cfg.Height = 1
	}
	if cfg.Width > MaxPixels/cfg.Height {
		cfg.Width = 1
		cfg.Height = 1
	}
	if !isFinite(cfg.FovY) || cfg.FovY <= 0 {
		cfg.FovY = 60
	}
	if !isFinite(cfg.Near) || cfg.Near <= 0 {
		cfg.Near = 0.1
	}
	if !isFinite(cfg.Far) || cfg.Far <= cfg.Near {
		cfg.Far = 100
	}
	if !isFinite(cfg.Radius) || cfg.Radius <= 0 {
		cfg.Radius = 0.5
	}

	k := &AoKernel{
		cfg:        cfg,
		w:          cfg.Width,
		h:          cfg.Height,
		near:       cfg.Near,
		far:        cfg.Far,
		lastIndex:  -1,
		sigma:      DefaultSigma,
		depthSigma: DefaultDepthSigma,
	}
	k.allocateSurfaceLocked()
	return k
}

// BuildKernel 生成半球采样核。
func (k *AoKernel) BuildKernel(n int, seed uint64) error {
	if n < 1 || n > MaxKernelSamples {
		return ErrKernelSize
	}

	const hemisphereZ = 0.8660254037844386
	baseAngle := float64(seed%628) / 100
	kernel := make([]Vec3, n)
	for i := range kernel {
		angle := baseAngle + float64(i)*GoldenAngle
		scale := float64(i+1) / float64(n)
		kernel[i] = Vec3{
			X: math.Cos(angle) * 0.5 * scale,
			Y: math.Sin(angle) * 0.5 * scale,
			Z: hemisphereZ * scale,
		}
	}

	k.mu.Lock()
	k.kernel = kernel
	k.samples = 0
	k.rejected = 0
	k.mu.Unlock()
	return nil
}

// KernelSize 返回采样核大小。
func (k *AoKernel) KernelSize() int {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return len(k.kernel)
}

// KernelAt 返回第 i 个核向量。
func (k *AoKernel) KernelAt(i int) Vec3 {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if i < 0 || i >= len(k.kernel) {
		return Vec3{}
	}
	return k.kernel[i]
}

// Sample 估计 uv 处像素的遮蔽率。
func (k *AoKernel) Sample(depth []float32, normal []Vec3, uv Vec2) float64 {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.samples = 0
	k.rejected = 0

	w, h := k.w, k.h
	needed := w * h
	if w <= 0 || h <= 0 || len(depth) < needed || len(normal) < needed {
		return 1
	}

	idx := pixelIndex(uv, w, h)
	centerDepth := depth[idx]
	if !isFinite(float64(centerDepth)) ||
		centerDepth >= FarDepthThreshold ||
		normalLength(normal[idx]) <= ZeroNormalLength {
		k.storeLocked(idx, 1, false, centerDepth)
		return 1
	}

	k.storeLocked(idx, 1, true, centerDepth)
	if len(k.kernel) == 0 {
		return 1
	}

	radius := k.cfg.Radius
	rpx := radius * k.radiusScaleLocked() * float64(minInt(w, h)) * 0.5
	x, y := idx%w, idx/w
	occluded := 0

	for _, sample := range k.kernel {
		dx := int(math.Round(sample.X * rpx))
		dy := int(math.Round(sample.Y * rpx))
		sx, sy := x+dx, y+dy
		if sx < 0 || sx >= w || sy < 0 || sy >= h {
			k.rejected++
			continue
		}

		nearDepth := depth[sy*w+sx]
		difference := float64(centerDepth) - float64(nearDepth)
		if float64(nearDepth) < float64(centerDepth)-DepthEpsilon &&
			difference <= 2*radius {
			occluded++
		}
	}

	value := 1 - float64(occluded)/float64(len(k.kernel))
	k.ao[idx] = value
	k.samples = len(k.kernel)
	return value
}

// Occlusion 把当前遮蔽率按半径放大并钳制。
func (k *AoKernel) Occlusion(radius float64) float64 {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.lastIndex < 0 || k.lastIndex >= len(k.ao) {
		return 0
	}
	return clamp01(k.ao[k.lastIndex] * radius * k.radiusScaleLocked())
}

// RadiusScale 返回投影半径缩放系数。
func (k *AoKernel) RadiusScale() float64 {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.radiusScaleLocked()
}

// Blur 对遮蔽图做保边模糊。
func (k *AoKernel) Blur(kernel int, sigma, depthSigma float64) {
	radius := kernel
	if radius < 1 {
		radius = 1
	}
	if radius > MaxBlurRadius {
		radius = MaxBlurRadius
	}
	if radius%2 == 0 {
		radius++
	}
	if sigma <= 0 {
		sigma = DefaultSigma
	}
	if depthSigma <= 0 {
		depthSigma = DefaultDepthSigma
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	k.blurRadius = radius
	k.sigma = sigma
	k.depthSigma = depthSigma

	w, h := k.w, k.h
	if w <= 0 || h <= 0 || len(k.ao) != w*h ||
		len(k.lastDepth) != w*h || len(k.valid) != w*h {
		return
	}

	source := append([]float64(nil), k.ao...)
	result := append([]float64(nil), k.ao...)
	twoSigmaSquared := 2 * sigma * sigma
	rejected := 0

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			if !k.valid[idx] {
				continue
			}
			centerDepth := float64(k.lastDepth[idx])
			sum, weightSum := 0.0, 0.0
			for oy := -radius; oy <= radius; oy++ {
				for ox := -radius; ox <= radius; ox++ {
					if ox*ox+oy*oy > radius*radius {
						continue
					}
					sx, sy := x+ox, y+oy
					if sx < 0 || sx >= w || sy < 0 || sy >= h {
						continue
					}
					neighbor := sy*w + sx
					if !k.valid[neighbor] {
						continue
					}
					if math.Abs(float64(k.lastDepth[neighbor])-centerDepth) > depthSigma {
						rejected++
						continue
					}

					distanceSquared := float64(ox*ox + oy*oy)
					weight := 1.0
					if twoSigmaSquared > 0 {
						weight = math.Exp(-distanceSquared / twoSigmaSquared)
					} else if distanceSquared > 0 {
						weight = 0
					}
					sum += source[neighbor] * weight
					weightSum += weight
				}
			}
			if weightSum > 0 {
				result[idx] = sum / weightSum
			}
		}
	}

	k.ao = result
	k.rejected = rejected
}

// BlurRadius 返回最近一次模糊的核半径。
func (k *AoKernel) BlurRadius() int {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.blurRadius
}

// SetProjection 更新近远平面。
func (k *AoKernel) SetProjection(near, far float64) {
	if !isFinite(near) || !isFinite(far) || near <= 0 || far <= near {
		return
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	k.near = near
	k.far = far
	k.cfg.Near = near
	k.cfg.Far = far
	k.lastIndex = -1
	k.samples = 0
	k.rejected = 0
	for i := range k.ao {
		k.ao[i] = 1
	}
	for i := range k.valid {
		k.valid[i] = false
	}
}

// SetSize 设置表面像素分辨率。
func (k *AoKernel) SetSize(w, h int) error {
	if w <= 0 || h <= 0 || w > MaxPixels/h {
		return ErrSize
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	k.w = w
	k.h = h
	k.cfg.Width = w
	k.cfg.Height = h
	k.lastIndex = -1
	k.samples = 0
	k.rejected = 0
	k.allocateSurfaceLocked()
	return nil
}

// Dims 返回表面分辨率。
func (k *AoKernel) Dims() (int, int) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.w, k.h
}

// Reset 清空采样核与遮蔽图。
func (k *AoKernel) Reset() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kernel = nil
	k.blurRadius = 0
	k.sigma = DefaultSigma
	k.depthSigma = DefaultDepthSigma
	k.lastIndex = -1
	k.samples = 0
	k.rejected = 0
	k.allocateSurfaceLocked()
}

// Stats 返回采样器状态。
func (k *AoKernel) Stats() KernelStats {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return KernelStats{
		KernelSize: len(k.kernel),
		Samples:    k.samples,
		BlurRadius: k.blurRadius,
		Rejected:   k.rejected,
	}
}

func (k *AoKernel) radiusScaleLocked() float64 {
	if k.far <= 0 {
		return 0
	}
	return (k.far - k.near) / k.far
}

func (k *AoKernel) allocateSurfaceLocked() {
	size := k.w * k.h
	if size < 0 {
		size = 0
	}
	k.ao = make([]float64, size)
	for i := range k.ao {
		k.ao[i] = 1
	}
	k.lastDepth = make([]float32, size)
	k.valid = make([]bool, size)
}

func (k *AoKernel) storeLocked(index int, value float64, valid bool, depth float32) {
	if index < 0 || index >= len(k.ao) {
		return
	}
	k.ao[index] = value
	k.lastDepth[index] = depth
	k.valid[index] = valid
	k.lastIndex = index
}

func pixelIndex(uv Vec2, w, h int) int {
	x := pixelCoordinate(uv.X, w)
	y := pixelCoordinate(uv.Y, h)
	return y*w + x
}

func pixelCoordinate(value float64, size int) int {
	if size <= 0 || math.IsNaN(value) || value <= 0 {
		return 0
	}
	if value >= 1 {
		return size - 1
	}
	coordinate := int(math.Floor(value * float64(size)))
	if coordinate >= size {
		return size - 1
	}
	return coordinate
}

func normalLength(v Vec3) float64 {
	if !isFinite(v.X) || !isFinite(v.Y) || !isFinite(v.Z) {
		return 0
	}
	return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
}

func clamp01(value float64) float64 {
	if !isFinite(value) || value <= 0 {
		return 0
	}
	if value >= 1 {
		return 1
	}
	return value
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
