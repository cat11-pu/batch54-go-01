package task

import (
	"errors"
	"math"
	"sync"
)

// 对外错误码。
var (
	ErrImageSize  = errors.New("invalid image size")
	ErrThreshold  = errors.New("invalid threshold")
	ErrKnee       = errors.New("invalid knee")
	ErrLevelRange = errors.New("level out of range")
)

// 亮度与级数常量。
const (
	MaxMipLevels   = 8
	MaxHalfFloat   = 65504
	LumaR          = 0.2126
	LumaG          = 0.7152
	LumaB          = 0.0722
	DefaultMaxMips = 6
)

// HDRImage 是三通道浮点图像。
type HDRImage struct {
	Width  int
	Height int
	Pixels []float32
}

// BloomConfig 是泛光链配置。
type BloomConfig struct {
	MaxLevels int
}

// BloomStats 描述泛光链状态。
type BloomStats struct {
	Levels    int
	Truncated bool
	Clamped   int
}

// BloomLevel 是多级泛光链。
type BloomLevel struct {
	mu        sync.RWMutex
	maxLevels int
	truncated bool
	levels    []HDRImage
	dirt      []float32
	stats     BloomStats
}

// NewBloomLevel 创建泛光链。
func NewBloomLevel(cfg BloomConfig) *BloomLevel {
	maxLevels := cfg.MaxLevels
	truncated := false
	if maxLevels <= 0 {
		maxLevels = DefaultMaxMips
	}
	if maxLevels > MaxMipLevels {
		maxLevels = MaxMipLevels
		truncated = true
	}
	return &BloomLevel{
		maxLevels: maxLevels,
		truncated: truncated,
	}
}

// Extract 按亮度提取首级并构建整条链。
func (b *BloomLevel) Extract(src HDRImage, threshold, knee float64) error {
	if src.Width <= 0 || src.Height <= 0 || len(src.Pixels) != src.Width*src.Height*3 {
		return ErrImageSize
	}
	if threshold < 0 || math.IsNaN(threshold) || math.IsInf(threshold, 0) {
		return ErrThreshold
	}
	if knee < 0 || knee > threshold || math.IsNaN(knee) || math.IsInf(knee, 0) {
		return ErrKnee
	}

	clamped := extractPixels(src, threshold, knee)

	b.mu.Lock()
	defer b.mu.Unlock()

	b.levels = make([]HDRImage, 0, b.maxLevels)
	b.dirt = nil

	first := HDRImage{
		Width:  src.Width,
		Height: src.Height,
		Pixels: clamped.pixels,
	}
	b.levels = append(b.levels, first)

	for len(b.levels) < b.maxLevels {
		prev := b.levels[len(b.levels)-1]
		nextW := (prev.Width + 1) / 2
		nextH := (prev.Height + 1) / 2
		if nextW < 1 || nextH < 1 || (nextW == 1 && nextH == 1 && prev.Width == 1 && prev.Height == 1) {
			break
		}
		b.levels = append(b.levels, downsampleImage(prev, nextW, nextH))
		if nextW == 1 && nextH == 1 {
			break
		}
	}

	b.stats = BloomStats{
		Levels:    len(b.levels),
		Truncated: b.truncated,
		Clamped:   clamped.count,
	}
	return nil
}

// Downsample 从上一级重建指定级。
func (b *BloomLevel) Downsample(level int) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if level < 1 || level >= len(b.levels) {
		return ErrLevelRange
	}
	prev := b.levels[level-1]
	target := b.levels[level]
	b.levels[level] = downsampleImage(prev, target.Width, target.Height)
	return nil
}

// Upsample 把指定级升采样并按权重累加到上一级。
func (b *BloomLevel) Upsample(level int, weight float64) {
	if math.IsNaN(weight) || math.IsInf(weight, 0) || weight <= 0 {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if level < 1 || level >= len(b.levels) {
		return
	}
	src := b.levels[level]
	dst := &b.levels[level-1]
	for y := 0; y < dst.Height; y++ {
		sy := y / 2
		if sy >= src.Height {
			sy = src.Height - 1
		}
		for x := 0; x < dst.Width; x++ {
			sx := x / 2
			if sx >= src.Width {
				sx = src.Width - 1
			}
			dstIdx := (y*dst.Width + x) * 3
			srcIdx := (sy*src.Width + sx) * 3
			for c := 0; c < 3; c++ {
				dst.Pixels[dstIdx+c] += float32(weight) * src.Pixels[srcIdx+c]
			}
		}
	}
}

// Composite 返回合成结果。
func (b *BloomLevel) Composite() HDRImage {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if len(b.levels) == 0 {
		return HDRImage{}
	}
	first := b.levels[0]
	out := HDRImage{
		Width:  first.Width,
		Height: first.Height,
		Pixels: append([]float32(nil), first.Pixels...),
	}
	if len(b.dirt) == out.Width*out.Height {
		for i := 0; i < out.Width*out.Height; i++ {
			scale := 1 + b.dirt[i]
			for c := 0; c < 3; c++ {
				out.Pixels[i*3+c] *= scale
			}
		}
	}
	return out
}

// SetDirt 设置脏污遮罩。
func (b *BloomLevel) SetDirt(mask []float32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dirt = append([]float32(nil), mask...)
}

// Energy 返回各级面积加权平均能量。
func (b *BloomLevel) Energy() float64 {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if len(b.levels) == 0 {
		return 0
	}
	total := 0.0
	for _, lv := range b.levels {
		sum := 0.0
		for _, v := range lv.Pixels {
			sum += float64(v)
		}
		total += sum / float64(len(lv.Pixels))
	}
	return total / float64(len(b.levels))
}

// Reset 清空整条链。
func (b *BloomLevel) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.levels = nil
	b.dirt = nil
	b.stats = BloomStats{}
}

// LevelCount 返回当前级数。
func (b *BloomLevel) LevelCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.levels)
}

// Level 返回第 i 级的副本。
func (b *BloomLevel) Level(i int) HDRImage {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if i < 0 || i >= len(b.levels) {
		return HDRImage{}
	}
	lv := b.levels[i]
	return HDRImage{
		Width:  lv.Width,
		Height: lv.Height,
		Pixels: append([]float32(nil), lv.Pixels...),
	}
}

// Stats 返回泛光链状态。
func (b *BloomLevel) Stats() BloomStats {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.stats
}

type extractResult struct {
	pixels []float32
	count  int
}

// extractPixels 钳制非法输入并按软阈值膝区提取亮度。
func extractPixels(src HDRImage, threshold, knee float64) extractResult {
	count := src.Width * src.Height
	out := make([]float32, count*3)
	clampedCount := 0

	for i := 0; i < count; i++ {
		base := i * 3
		inputClamped := false
		var channels [3]float32
		for c := 0; c < 3; c++ {
			v, wasClamped := clampHalf(src.Pixels[base+c])
			channels[c] = v
			if wasClamped {
				inputClamped = true
			}
		}

		if inputClamped {
			copy(out[base:base+3], channels[:])
			clampedCount++
			continue
		}

		luma := LumaR*float64(channels[0]) +
			LumaG*float64(channels[1]) +
			LumaB*float64(channels[2])

		scale := softKneeScale(luma, threshold, knee)
		outputClamped := false
		for c := 0; c < 3; c++ {
			v := float64(channels[c]) * scale
			cv, wasClamped := clampHalf(float32(v))
			out[base+c] = cv
			if wasClamped {
				outputClamped = true
			}
		}
		if inputClamped || outputClamped {
			clampedCount++
		}
	}

	return extractResult{pixels: out, count: clampedCount}
}

// softKneeScale 实现端点连续的二次曲线软阈值衰减。
func softKneeScale(luma, threshold, knee float64) float64 {
	switch {
	case math.IsNaN(luma):
		return 0
	case math.IsInf(luma, 1):
		return 1
	case luma <= threshold-knee:
		return 0
	case luma >= threshold+knee:
		if luma == 0 {
			return 0
		}
		return (luma - threshold) / luma
	default:
		if knee == 0 {
			if luma <= threshold {
				return 0
			}
			if luma == 0 {
				return 0
			}
			return (luma - threshold) / luma
		}
		diff := luma - (threshold - knee)
		return diff * diff / (4 * knee * luma)
	}
}

// clampHalf 将通道值钳制到半精度浮点可表示范围，非有限值按符号钳制。
func clampHalf(v float32) (float32, bool) {
	switch {
	case math.IsNaN(float64(v)):
		return MaxHalfFloat, true
	case math.IsInf(float64(v), 1):
		return MaxHalfFloat, true
	case math.IsInf(float64(v), -1):
		return -MaxHalfFloat, true
	case v > MaxHalfFloat:
		return MaxHalfFloat, true
	case v < -MaxHalfFloat:
		return -MaxHalfFloat, true
	default:
		return v, false
	}
}

// downsampleImage 用 2 乘 2 面积平均生成目标尺寸图像。
func downsampleImage(prev HDRImage, targetW, targetH int) HDRImage {
	dst := HDRImage{
		Width:  targetW,
		Height: targetH,
		Pixels: make([]float32, targetW*targetH*3),
	}
	for y := 0; y < targetH; y++ {
		y0 := y * 2
		y1 := y0 + 1
		if y1 >= prev.Height {
			y1 = prev.Height - 1
		}
		for x := 0; x < targetW; x++ {
			x0 := x * 2
			x1 := x0 + 1
			if x1 >= prev.Width {
				x1 = prev.Width - 1
			}
			idx00 := (y0*prev.Width + x0) * 3
			idx01 := (y0*prev.Width + x1) * 3
			idx10 := (y1*prev.Width + x0) * 3
			idx11 := (y1*prev.Width + x1) * 3
			dstIdx := (y*targetW + x) * 3
			for c := 0; c < 3; c++ {
				dst.Pixels[dstIdx+c] = (prev.Pixels[idx00+c] +
					prev.Pixels[idx01+c] +
					prev.Pixels[idx10+c] +
					prev.Pixels[idx11+c]) / 4
			}
		}
	}
	return dst
}
