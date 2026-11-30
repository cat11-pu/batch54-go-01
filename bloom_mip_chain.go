package task

import (
	"errors"
	"sync"
)

// 对外错误码。
var (
	ErrImageSize  = errors.New("invalid image size")
	ErrThreshold  = errors.New("invalid threshold")
	ErrKnee       = errors.New("invalid knee")
	ErrLevelRange = errors.New("level out of range")

	errNotImplemented = errors.New("not implemented")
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
	levels    []HDRImage
	dirt      []float32
	composite HDRImage
	stats     BloomStats
}

// NewBloomLevel 创建泛光链。
func NewBloomLevel(cfg BloomConfig) *BloomLevel {
	return &BloomLevel{maxLevels: cfg.MaxLevels}
}

// Extract 按亮度提取首级并构建整条链。
func (b *BloomLevel) Extract(src HDRImage, threshold, knee float64) error {
	return errNotImplemented
}

// Downsample 从上一级重建指定级。
func (b *BloomLevel) Downsample(level int) error {
	return errNotImplemented
}

// Upsample 把指定级升采样并按权重累加到上一级。
func (b *BloomLevel) Upsample(level int, weight float64) {
}

// Composite 返回合成结果。
func (b *BloomLevel) Composite() HDRImage {
	return HDRImage{}
}

// SetDirt 设置脏污遮罩。
func (b *BloomLevel) SetDirt(mask []float32) {
}

// Energy 返回各级面积加权平均能量。
func (b *BloomLevel) Energy() float64 {
	return 0
}

// Reset 清空整条链。
func (b *BloomLevel) Reset() {
}

// LevelCount 返回当前级数。
func (b *BloomLevel) LevelCount() int {
	return 0
}

// Level 返回第 i 级的副本。
func (b *BloomLevel) Level(i int) HDRImage {
	return HDRImage{}
}

// Stats 返回泛光链状态。
func (b *BloomLevel) Stats() BloomStats {
	return BloomStats{}
}
