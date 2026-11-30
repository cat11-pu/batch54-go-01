package task

import "errors"

// 参考时间基：换算后的时间统一以毫秒计，1 个 tick 等于 1ms。
const (
	RefTimescale = 1000

	DefaultMaxTracks         = 8
	DefaultPerTrackBytes     = 4 << 20
	DefaultTotalBytes        = 16 << 20
	DefaultInterleaveDepthMS = 500
	DefaultMaxGapMS          = 2000
	MaxTimescale             = 1000000
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidTrack     = errors.New("invalid track id")
	ErrInvalidTimescale = errors.New("invalid timescale")
	ErrTrackExists      = errors.New("track already registered")
	ErrTrackLimit       = errors.New("track limit reached")
	ErrUnknownTrack     = errors.New("unknown track")
	ErrInvalidChunk     = errors.New("invalid chunk")
	ErrTrackBacklog     = errors.New("track backlog limit exceeded")
	ErrQueueFull        = errors.New("queue capacity exceeded")
	ErrDTSSkew          = errors.New("dts regression on track")
	ErrInterleaveDepth  = errors.New("interleave depth exceeded")
	ErrGapExceeded      = errors.New("gap between chunks exceeded")
	ErrInvalidLimit     = errors.New("invalid limit")
	ErrSnapshotCorrupt  = errors.New("snapshot corrupt")
)

// Chunk 是一条轨道上待写出的数据块，DTS 以该轨道自身的 timescale 为单位。
type Chunk struct {
	Track    string
	DTS      uint64
	Duration uint64
	Size     int
	Keyframe bool
}

// TrackState 是快照中单条轨道的状态。
type TrackState struct {
	ID            string
	Timescale     uint32
	Order         int
	Chunks        []Chunk
	Bytes         int
	LastWrittenMS uint64
	Written       int
}

// InterleaveSnapshot 是调度器的完整可恢复状态。
type InterleaveSnapshot struct {
	Tracks     []TrackState
	TotalBytes int
	WriteSeq   uint64
	DepthMS    int
	MaxGapMS   int
}

// InterleaveConfig 是构造参数，零值字段取默认值。
type InterleaveConfig struct {
	MaxTracks         int
	PerTrackBytes     int
	TotalBytes        int
	InterleaveDepthMS int
	MaxGapMS          int
}

// InterleaveChunk 按换算后的 DTS 在多条轨道之间调度写出顺序。
type InterleaveChunk struct {
	cfg InterleaveConfig
}

// NewInterleaveWriter 构造一个交织写块调度器。
func NewInterleaveWriter(cfg InterleaveConfig) *InterleaveChunk {
	return &InterleaveChunk{cfg: cfg}
}

// AddTrack 注册一条轨道并登记其时间基。
func (w *InterleaveChunk) AddTrack(id string, timescale uint32) error {
	return errNotImplemented
}

// PushChunk 把一块数据追加到指定轨道的队尾。
func (w *InterleaveChunk) PushChunk(track string, c Chunk) error {
	return errNotImplemented
}

// NextWrite 取出当前应当写出的块并将其出队。
func (w *InterleaveChunk) NextWrite() (Chunk, bool) {
	return Chunk{}, false
}

// Peek 查看当前应当写出的块，但不出队。
func (w *InterleaveChunk) Peek() (Chunk, bool) {
	return Chunk{}, false
}

// HeadDTS 返回指定轨道队首块换算到参考时间基后的 DTS。
func (w *InterleaveChunk) HeadDTS(track string) (uint64, bool) {
	return 0, false
}

// SetInterleaveDepth 设置单轨积压允许的最大时间跨度。
func (w *InterleaveChunk) SetInterleaveDepth(ms int) error {
	return errNotImplemented
}

// SetMaxGap 设置单轨相邻两块之间允许的最大时间间隔。
func (w *InterleaveChunk) SetMaxGap(ms int) error {
	return errNotImplemented
}

// Flush 按全局顺序吐出全部排队块并清空队列。
func (w *InterleaveChunk) Flush() []Chunk {
	return nil
}

// Snapshot 导出可恢复的调度状态。
func (w *InterleaveChunk) Snapshot() InterleaveSnapshot {
	return InterleaveSnapshot{}
}

// Restore 从快照恢复调度状态。
func (w *InterleaveChunk) Restore(s InterleaveSnapshot) error {
	return errNotImplemented
}

// TrackQueued 返回指定轨道当前排队的块数。
func (w *InterleaveChunk) TrackQueued(id string) (int, bool) {
	return 0, false
}

// TrackIDs 按注册顺序返回全部轨道标识。
func (w *InterleaveChunk) TrackIDs() []string {
	return nil
}

// TrackCount 返回已注册的轨道数量。
func (w *InterleaveChunk) TrackCount() int {
	return 0
}

// BytesBuffered 返回所有轨道排队块占用的总字节数。
func (w *InterleaveChunk) BytesBuffered() int {
	return 0
}

// WrittenCount 返回已经写出的块数。
func (w *InterleaveChunk) WrittenCount() int {
	return 0
}
