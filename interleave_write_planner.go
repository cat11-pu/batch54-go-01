package task

import (
	"errors"
	"math/bits"
	"sort"
	"sync"
)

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

type trackState struct {
	id            string
	timescale     uint32
	order         int
	chunks        []Chunk
	head          int
	bytes         int
	lastWrittenMS uint64
	written       int
}

func (t *trackState) queued() int {
	return len(t.chunks) - t.head
}

func (t *trackState) appendChunk(c Chunk) {
	if t.head > 0 && t.head*2 >= len(t.chunks) {
		remaining := len(t.chunks) - t.head
		copy(t.chunks[:remaining], t.chunks[t.head:])
		for i := remaining; i < len(t.chunks); i++ {
			t.chunks[i] = Chunk{}
		}
		t.chunks = t.chunks[:remaining]
		t.head = 0
	}
	t.chunks = append(t.chunks, c)
}

func (t *trackState) popChunk() Chunk {
	c := t.chunks[t.head]
	t.chunks[t.head] = Chunk{}
	t.head++
	if t.head == len(t.chunks) {
		t.chunks = t.chunks[:0]
		t.head = 0
	}
	return c
}

// InterleaveChunk 按换算后的 DTS 在多条轨道之间调度写出顺序。
type InterleaveChunk struct {
	mu sync.Mutex

	cfg          InterleaveConfig
	tracks       []*trackState
	byID         map[string]*trackState
	totalBytes   int
	totalWritten uint64
	nextOrder    int
	initialized  bool
}

// NewInterleaveWriter 构造一个交织写块调度器。
func NewInterleaveWriter(cfg InterleaveConfig) *InterleaveChunk {
	return &InterleaveChunk{
		cfg:         normalizeConfig(cfg),
		byID:        make(map[string]*trackState),
		initialized: true,
	}
}

func normalizeConfig(cfg InterleaveConfig) InterleaveConfig {
	if cfg.MaxTracks <= 0 {
		cfg.MaxTracks = DefaultMaxTracks
	}
	if cfg.PerTrackBytes <= 0 {
		cfg.PerTrackBytes = DefaultPerTrackBytes
	}
	if cfg.TotalBytes <= 0 {
		cfg.TotalBytes = DefaultTotalBytes
	}
	if cfg.InterleaveDepthMS <= 0 {
		cfg.InterleaveDepthMS = DefaultInterleaveDepthMS
	}
	if cfg.MaxGapMS <= 0 {
		cfg.MaxGapMS = DefaultMaxGapMS
	}
	return cfg
}

func (w *InterleaveChunk) initLocked() {
	if !w.initialized {
		w.cfg = normalizeConfig(w.cfg)
		w.initialized = true
	}
	if w.byID == nil {
		w.byID = make(map[string]*trackState)
	}
}

// convertDTS 把轨道时间基下的 DTS 向下取整换算到毫秒。
func convertDTS(dts uint64, timescale uint32) uint64 {
	ts := uint64(timescale)
	if ts == 0 {
		return 0
	}
	hi, lo := bits.Mul64(dts, uint64(RefTimescale))
	if hi >= ts {
		return ^uint64(0)
	}
	q, _ := bits.Div64(hi, lo, ts)
	return q
}

func absDiff(a, b uint64) uint64 {
	if a >= b {
		return a - b
	}
	return b - a
}

// AddTrack 注册一条轨道并登记其时间基。
func (w *InterleaveChunk) AddTrack(id string, timescale uint32) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	if id == "" {
		return ErrInvalidTrack
	}
	if timescale == 0 || timescale > MaxTimescale {
		return ErrInvalidTimescale
	}
	if _, ok := w.byID[id]; ok {
		return ErrTrackExists
	}
	if len(w.tracks) >= w.cfg.MaxTracks {
		return ErrTrackLimit
	}

	t := &trackState{
		id:        id,
		timescale: timescale,
		order:     w.nextOrder,
	}
	w.nextOrder++
	w.tracks = append(w.tracks, t)
	w.byID[id] = t
	return nil
}

// PushChunk 把一块数据追加到指定轨道的队尾。
func (w *InterleaveChunk) PushChunk(track string, c Chunk) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	t, ok := w.byID[track]
	if !ok {
		return ErrUnknownTrack
	}
	if c.Size <= 0 {
		return ErrInvalidChunk
	}

	if c.Size > w.cfg.PerTrackBytes-t.bytes {
		return ErrTrackBacklog
	}
	if c.Size > w.cfg.TotalBytes-w.totalBytes {
		return ErrQueueFull
	}

	if t.queued() > 0 {
		tail := t.chunks[len(t.chunks)-1]
		if c.DTS < tail.DTS {
			return ErrDTSSkew
		}
	}

	newMS := convertDTS(c.DTS, t.timescale)

	if t.queued() > 0 {
		headMS := convertDTS(t.chunks[t.head].DTS, t.timescale)
		if absDiff(newMS, headMS) > uint64(w.cfg.InterleaveDepthMS) {
			return ErrInterleaveDepth
		}
	}

	if t.written > 0 {
		if absDiff(newMS, t.lastWrittenMS) > uint64(w.cfg.MaxGapMS) {
			return ErrGapExceeded
		}
	} else if t.queued() > 0 {
		tailMS := convertDTS(t.chunks[len(t.chunks)-1].DTS, t.timescale)
		if absDiff(newMS, tailMS) > uint64(w.cfg.MaxGapMS) {
			return ErrGapExceeded
		}
	}

	c.Track = track
	t.appendChunk(c)
	t.bytes += c.Size
	w.totalBytes += c.Size
	return nil
}

func (w *InterleaveChunk) pickLocked() (*trackState, bool) {
	var best *trackState
	var bestMS uint64
	for _, t := range w.tracks {
		if t.queued() == 0 {
			continue
		}
		ms := convertDTS(t.chunks[t.head].DTS, t.timescale)
		if best == nil || ms < bestMS {
			best = t
			bestMS = ms
		}
	}
	return best, best != nil
}

func (w *InterleaveChunk) popLocked(t *trackState) Chunk {
	c := t.popChunk()
	c.Track = t.id
	t.bytes -= c.Size
	w.totalBytes -= c.Size
	t.written++
	t.lastWrittenMS = convertDTS(c.DTS, t.timescale)
	w.totalWritten++
	return c
}

// NextWrite 取出当前应当写出的块并将其出队。
func (w *InterleaveChunk) NextWrite() (Chunk, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	t, ok := w.pickLocked()
	if !ok {
		return Chunk{}, false
	}
	return w.popLocked(t), true
}

// Peek 查看当前应当写出的块，但不出队。
func (w *InterleaveChunk) Peek() (Chunk, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	t, ok := w.pickLocked()
	if !ok {
		return Chunk{}, false
	}
	c := t.chunks[t.head]
	c.Track = t.id
	return c, true
}

// HeadDTS 返回指定轨道队首块换算到参考时间基后的 DTS。
func (w *InterleaveChunk) HeadDTS(track string) (uint64, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	t, ok := w.byID[track]
	if !ok || t.queued() == 0 {
		return 0, false
	}
	return convertDTS(t.chunks[t.head].DTS, t.timescale), true
}

// SetInterleaveDepth 设置单轨积压允许的最大时间跨度。
func (w *InterleaveChunk) SetInterleaveDepth(ms int) error {
	if ms < 0 {
		return ErrInvalidLimit
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()
	w.cfg.InterleaveDepthMS = ms
	return nil
}

// SetMaxGap 设置单轨相邻两块之间允许的最大时间间隔。
func (w *InterleaveChunk) SetMaxGap(ms int) error {
	if ms < 0 {
		return ErrInvalidLimit
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()
	w.cfg.MaxGapMS = ms
	return nil
}

// Flush 按全局顺序吐出全部排队块并清空队列。
func (w *InterleaveChunk) Flush() []Chunk {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	total := 0
	for _, t := range w.tracks {
		total += t.queued()
	}
	if total == 0 {
		return nil
	}

	out := make([]Chunk, 0, total)
	for {
		t, ok := w.pickLocked()
		if !ok {
			break
		}
		out = append(out, w.popLocked(t))
	}
	return out
}

// Snapshot 导出可恢复的调度状态。
func (w *InterleaveChunk) Snapshot() InterleaveSnapshot {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	s := InterleaveSnapshot{
		TotalBytes: w.totalBytes,
		WriteSeq:   w.totalWritten,
		DepthMS:    w.cfg.InterleaveDepthMS,
		MaxGapMS:   w.cfg.MaxGapMS,
	}
	if len(w.tracks) > 0 {
		s.Tracks = make([]TrackState, 0, len(w.tracks))
	}
	for _, t := range w.tracks {
		var chunks []Chunk
		if n := t.queued(); n > 0 {
			chunks = make([]Chunk, n)
			copy(chunks, t.chunks[t.head:])
		}
		s.Tracks = append(s.Tracks, TrackState{
			ID:            t.id,
			Timescale:     t.timescale,
			Order:         t.order,
			Chunks:        chunks,
			Bytes:         t.bytes,
			LastWrittenMS: t.lastWrittenMS,
			Written:       t.written,
		})
	}
	return s
}

// Restore 从快照恢复调度状态。
func (w *InterleaveChunk) Restore(s InterleaveSnapshot) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	if len(s.Tracks) > w.cfg.MaxTracks || s.DepthMS < 0 || s.MaxGapMS < 0 {
		return ErrSnapshotCorrupt
	}

	seen := make(map[string]struct{}, len(s.Tracks))
	newTracks := make([]*trackState, 0, len(s.Tracks))
	totalBytes := 0
	nextOrder := 0

	for _, st := range s.Tracks {
		if st.ID == "" {
			return ErrSnapshotCorrupt
		}
		if _, dup := seen[st.ID]; dup {
			return ErrSnapshotCorrupt
		}
		seen[st.ID] = struct{}{}
		if st.Timescale == 0 || st.Timescale > MaxTimescale || st.Written < 0 {
			return ErrSnapshotCorrupt
		}

		var chunks []Chunk
		trackBytes := 0
		var prevDTS uint64
		for i, c := range st.Chunks {
			if c.Size <= 0 {
				return ErrSnapshotCorrupt
			}
			if i > 0 && c.DTS < prevDTS {
				return ErrSnapshotCorrupt
			}
			prevDTS = c.DTS
			if c.Size > w.cfg.PerTrackBytes-trackBytes {
				return ErrSnapshotCorrupt
			}
			trackBytes += c.Size
			c.Track = st.ID
			chunks = append(chunks, c)
		}
		if trackBytes > w.cfg.TotalBytes-totalBytes {
			return ErrSnapshotCorrupt
		}
		totalBytes += trackBytes

		if st.Order >= nextOrder {
			nextOrder = st.Order + 1
		}
		newTracks = append(newTracks, &trackState{
			id:            st.ID,
			timescale:     st.Timescale,
			order:         st.Order,
			chunks:        chunks,
			bytes:         trackBytes,
			lastWrittenMS: st.LastWrittenMS,
			written:       st.Written,
		})
	}

	sort.SliceStable(newTracks, func(i, j int) bool {
		return newTracks[i].order < newTracks[j].order
	})

	byID := make(map[string]*trackState, len(newTracks))
	for _, t := range newTracks {
		byID[t.id] = t
	}

	w.tracks = newTracks
	w.byID = byID
	w.totalBytes = totalBytes
	w.totalWritten = s.WriteSeq
	w.cfg.InterleaveDepthMS = s.DepthMS
	w.cfg.MaxGapMS = s.MaxGapMS
	w.nextOrder = nextOrder
	return nil
}

// TrackQueued 返回指定轨道当前排队的块数。
func (w *InterleaveChunk) TrackQueued(id string) (int, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	t, ok := w.byID[id]
	if !ok {
		return 0, false
	}
	return t.queued(), true
}

// TrackIDs 按注册顺序返回全部轨道标识。
func (w *InterleaveChunk) TrackIDs() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()

	ids := make([]string, len(w.tracks))
	for i, t := range w.tracks {
		ids[i] = t.id
	}
	return ids
}

// TrackCount 返回已注册的轨道数量。
func (w *InterleaveChunk) TrackCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()
	return len(w.tracks)
}

// BytesBuffered 返回所有轨道排队块占用的总字节数。
func (w *InterleaveChunk) BytesBuffered() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()
	return w.totalBytes
}

// WrittenCount 返回已经写出的块数。
func (w *InterleaveChunk) WrittenCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.initLocked()
	return int(w.totalWritten)
}
