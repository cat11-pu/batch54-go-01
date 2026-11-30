package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidSample   = errors.New("invalid sample")
	ErrZeroDuration    = errors.New("zero sample duration")
	ErrInvalidTarget   = errors.New("invalid target bitrate")
	ErrInvalidBand     = errors.New("invalid alarm band")
	ErrSnapshotInvalid = errors.New("snapshot invalid")
)

// Sample 描述一段编码输出的字节数与时长。
type Sample struct {
	Track    string
	At       time.Time
	Bytes    int64
	Duration time.Duration
}

// Rate 描述一段窗口内的码率统计。
type Rate struct {
	Bytes   int64
	Samples int
	Bps     float64
}

// Alarm 描述一条轨道的偏差告警状态。
type Alarm struct {
	Track  string
	Bps    float64
	Target int64
	Ratio  float64
	Active bool
}

// MeterConfig 描述每条轨道的样本环容量。
type MeterConfig struct {
	CapacityPerTrack int
}

// MeterSnapshot 是码率表某一时刻的完整状态。
type MeterSnapshot struct {
	Capacity int
	BandLow  float64
	BandHigh float64
	Samples  map[string][]Sample
	Targets  map[string]int64
	Active   map[string]bool
	Dropped  int64
}

// RateWindow 对编码输出做多窗口码率统计与目标对账。
type RateWindow struct {
	cfg MeterConfig
}

// NewRateWindow 创建码率表。
func NewRateWindow(cfg MeterConfig) *RateWindow {
	return &RateWindow{cfg: cfg}
}

// AddSample 加入一个编码输出样本。
func (m *RateWindow) AddSample(s Sample) error {
	return errNotImplemented
}

// Window 返回指定轨道在给定窗口内的码率。
func (m *RateWindow) Window(track string, span time.Duration) (Rate, bool) {
	return Rate{}, false
}

// Check 返回指定轨道的偏差告警状态。
func (m *RateWindow) Check(track string, span time.Duration) (Alarm, bool) {
	return Alarm{}, false
}

// SetTarget 设置轨道目标码率，0 表示撤销目标。
func (m *RateWindow) SetTarget(track string, bps int64) error {
	return errNotImplemented
}

// SetAlarmBand 设置告警的滞回带。
func (m *RateWindow) SetAlarmBand(low, high float64) error {
	return errNotImplemented
}

// Reset 清空一条轨道的样本、目标与告警状态。
func (m *RateWindow) Reset(track string) error {
	return errNotImplemented
}

// Aggregate 返回最近一秒全部轨道的合计码率。
func (m *RateWindow) Aggregate() Rate {
	return Rate{}
}

// Dropped 返回因越窗而丢弃的样本数。
func (m *RateWindow) Dropped() int64 {
	return 0
}

// Snapshot 导出当前状态。
func (m *RateWindow) Snapshot() MeterSnapshot {
	return MeterSnapshot{}
}

// Restore 从快照恢复状态。
func (m *RateWindow) Restore(s MeterSnapshot) error {
	return errNotImplemented
}
