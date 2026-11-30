package task

import (
	"errors"
	"time"
)

const (
	DefaultIndexCap   = 4096
	DefaultMinVotes   = 2
	DefaultDecayAfter = time.Hour
	// BucketMS 是偏移投票的固定桶宽（毫秒）。
	BucketMS = 10
	// MaxPairs 是单条指纹允许的最大谱峰对数。
	MaxPairs = 4096
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidMedia      = errors.New("invalid media id")
	ErrEmptyFingerprint  = errors.New("empty fingerprint")
	ErrFingerprintTooBig = errors.New("fingerprint too large")
	ErrMediaExists       = errors.New("media already indexed")
	ErrIndexFull         = errors.New("index capacity exceeded")
	ErrInvalidCap        = errors.New("invalid index capacity")
	ErrInvalidVotes      = errors.New("invalid vote threshold")
	ErrInvalidTopK       = errors.New("invalid top-k")
	ErrInvalidDecay      = errors.New("invalid decay window")
	ErrSnapshotCorrupt   = errors.New("snapshot corrupt")
)

// PeakPair 是一对谱峰的哈希与目标峰相对锚点的时间偏移（毫秒）。
type PeakPair struct {
	Hash   uint32
	Offset int32
}

// PeakSet 是一条指纹，AnchorTime 是锚点在媒体时间轴上的位置。
type PeakSet struct {
	AnchorTime int32
	Pairs      []PeakPair
}

// Candidate 是一次查询给出的候选媒体。
type Candidate struct {
	MediaID    string
	OffsetMS   int
	Votes      int
	Confidence float64
}

// MediaEntry 是索引中一条媒体的完整指纹。
type MediaEntry struct {
	ID         string
	AnchorTime int32
	Pairs      []PeakPair
	AddedAt    time.Time
}

// IndexSnapshot 是索引的完整可恢复状态。
type IndexSnapshot struct {
	Media      []MediaEntry
	Cap        int
	MinVotes   int
	DecayAfter time.Duration
}

// IndexConfig 是索引的构造参数，零值字段取默认值。
type IndexConfig struct {
	IndexCap   int
	MinVotes   int
	DecayAfter time.Duration
}

// PeakPosting 维护音频指纹的倒排索引与偏移投票。
type PeakPosting struct {
	cfg IndexConfig
}

// NewFingerprintIndex 构造一个倒排索引。
func NewFingerprintIndex(cfg IndexConfig) *PeakPosting {
	return &PeakPosting{cfg: cfg}
}

// Add 把一条媒体指纹写入索引。
func (p *PeakPosting) Add(mediaID string, fp PeakSet) error {
	return errNotImplemented
}

// Query 按偏移投票返回候选媒体。
func (p *PeakPosting) Query(fp PeakSet, topK int) ([]Candidate, error) {
	return nil, errNotImplemented
}

// Remove 删除一条媒体并返回清除的谱峰对数。
func (p *PeakPosting) Remove(mediaID string) int {
	return 0
}

// SetIndexCap 设置索引可容纳的谱峰对总数。
func (p *PeakPosting) SetIndexCap(n int) error {
	return errNotImplemented
}

// SetMinVotes 设置候选进入结果所需的最小票数。
func (p *PeakPosting) SetMinVotes(v int) error {
	return errNotImplemented
}

// SetDecayAfter 设置指纹的保留窗口。
func (p *PeakPosting) SetDecayAfter(d time.Duration) error {
	return errNotImplemented
}

// Decay 清理超过保留窗口的媒体并返回清理数量。
func (p *PeakPosting) Decay(now time.Time) int {
	return 0
}

// Snapshot 导出可恢复的索引状态。
func (p *PeakPosting) Snapshot() IndexSnapshot {
	return IndexSnapshot{}
}

// Restore 从快照恢复索引状态。
func (p *PeakPosting) Restore(s IndexSnapshot) error {
	return errNotImplemented
}

// MediaCount 返回已索引的媒体数量。
func (p *PeakPosting) MediaCount() int {
	return 0
}

// PostingCount 返回索引中的谱峰对总数。
func (p *PeakPosting) PostingCount() int {
	return 0
}

// HasMedia 判断某条媒体是否在索引中。
func (p *PeakPosting) HasMedia(id string) bool {
	return false
}
