package task

import (
	"errors"
	"math"
	"sync"
)

// 水印瓦片网格与透明度区间。
const (
	// TilePixels 是单个瓦片在画面上的边长（像素）。
	TilePixels = 16
	// MaxGridSide 是网格单边允许的最大瓦片数。
	MaxGridSide = 64
	// MaxSequenceLen 是一次可抽取序列的最大长度。
	MaxSequenceLen = 4096

	MinOpacity = 0.25
	MaxOpacity = 0.55
)

var (
	ErrInvalidGrid         = errors.New("invalid tile grid")
	ErrInvalidViewer       = errors.New("invalid viewer id")
	ErrNoViewer            = errors.New("no active viewer")
	ErrFrameRewind         = errors.New("frame index rewound")
	ErrSafeAreaOutOfBounds = errors.New("safe area out of grid bounds")
	ErrSafeAreaTooSmall    = errors.New("safe area smaller than a tile")
	ErrSnapshotCorrupt     = errors.New("snapshot corrupt")
)

// TileID 是网格中一个瓦片的行列坐标，从 0 开始。
type TileID struct {
	Row int
	Col int
}

// Rect 是画面上的像素矩形。
type Rect struct {
	X int
	Y int
	W int
	H int
}

// MarkSpec 是某一帧应当嵌入的水印描述。
type MarkSpec struct {
	Viewer  string
	Frame   uint64
	Tile    TileID
	Opacity float64
}

// ViewerState 是一个查看者已登记的种子与已标记帧数。
type ViewerState struct {
	ID     string
	Seed   uint64
	Marked int
}

// WatermarkSnapshot 是序列编排器的完整可恢复状态。
type WatermarkSnapshot struct {
	Rows    int
	Cols    int
	Safe    Rect
	Viewers []ViewerState
	Active  string

	progress map[string]frameProgress
}

type frameProgress struct {
	frame uint64
	valid bool
}

type viewerRecord struct {
	id       string
	seed     uint64
	marked   int
	progress frameProgress
}

// WatermarkTile 按查看者种子与帧号编排水印瓦片。
type WatermarkTile struct {
	mu      sync.RWMutex
	rows    int
	cols    int
	safe    Rect
	active  string
	viewers map[string]*viewerRecord
	order   []string
}

// NewWatermarkTile 构造一个默认 8x8 网格的编排器。
func NewWatermarkTile() *WatermarkTile {
	w := &WatermarkTile{
		rows:    8,
		cols:    8,
		viewers: make(map[string]*viewerRecord),
	}
	w.safe = fullSafeArea(w.rows, w.cols)
	return w
}

// SetGrid 设置瓦片网格的行列数。
func (w *WatermarkTile) SetGrid(rows, cols int) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !validGrid(rows, cols) {
		return ErrInvalidGrid
	}

	w.rows = rows
	w.cols = cols
	if validateSafeArea(rows, cols, w.safe) != nil {
		w.safe = fullSafeArea(rows, cols)
	}
	return nil
}

// Grid 返回当前网格的行列数。
func (w *WatermarkTile) Grid() (int, int) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.rows, w.cols
}

// SetViewer 登记查看者及其种子并切换为当前查看者。
func (w *WatermarkTile) SetViewer(id string, seed uint64) error {
	if id == "" {
		return ErrInvalidViewer
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if w.viewers == nil {
		w.viewers = make(map[string]*viewerRecord)
	}
	if rec, ok := w.viewers[id]; ok {
		rec.seed = seed
	} else {
		w.viewers[id] = &viewerRecord{id: id, seed: seed}
		w.order = append(w.order, id)
	}
	w.active = id
	return nil
}

// ViewerSeed 返回查看者已登记的种子。
func (w *WatermarkTile) ViewerSeed(id string) (uint64, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()

	rec, ok := w.viewers[id]
	if !ok {
		return 0, false
	}
	return rec.seed, true
}

// ActiveViewer 返回当前查看者标识。
func (w *WatermarkTile) ActiveViewer() string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.active
}

// MarkFor 返回指定帧应当使用的水印瓦片与透明度。
func (w *WatermarkTile) MarkFor(frameIdx uint64) (MarkSpec, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	rec, ok := w.viewers[w.active]
	if !ok {
		return MarkSpec{}, ErrNoViewer
	}
	if rec.progress.valid && frameIdx < rec.progress.frame {
		return MarkSpec{}, ErrFrameRewind
	}

	tile, opacity, ok := w.tileFor(rec.seed, frameIdx)
	if !ok {
		return MarkSpec{}, ErrSafeAreaTooSmall
	}

	rec.progress.frame = frameIdx
	rec.progress.valid = true
	rec.marked++

	return MarkSpec{
		Viewer:  rec.id,
		Frame:   frameIdx,
		Tile:    tile,
		Opacity: opacity,
	}, nil
}

// ExtractableSequence 返回从第 0 帧起连续 n 帧的瓦片序列。
func (w *WatermarkTile) ExtractableSequence(n int) []TileID {
	if n <= 0 || n > MaxSequenceLen {
		return nil
	}

	w.mu.RLock()
	defer w.mu.RUnlock()

	rec, ok := w.viewers[w.active]
	if !ok {
		return nil
	}

	seq := make([]TileID, n)
	for frame := 0; frame < n; frame++ {
		tile, _, ok := w.tileFor(rec.seed, uint64(frame))
		if !ok {
			return nil
		}
		seq[frame] = tile
	}
	return seq
}

// Verify 核对一组样本是否与查看者的序列前缀一致。
func (w *WatermarkTile) Verify(samples []TileID, viewer string) bool {
	if len(samples) == 0 {
		return false
	}

	w.mu.RLock()
	defer w.mu.RUnlock()

	rec, ok := w.viewers[viewer]
	if !ok {
		return false
	}

	for frame, sample := range samples {
		tile, _, ok := w.tileFor(rec.seed, uint64(frame))
		if !ok || tile != sample {
			return false
		}
	}
	return true
}

// SetSafeArea 设置水印允许落入的安全区。
func (w *WatermarkTile) SetSafeArea(r Rect) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if err := validateSafeArea(w.rows, w.cols, r); err != nil {
		return err
	}
	w.safe = r
	return nil
}

// SafeArea 返回当前安全区。
func (w *WatermarkTile) SafeArea() Rect {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.safe
}

// TileCount 返回网格的瓦片总数。
func (w *WatermarkTile) TileCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if !validGrid(w.rows, w.cols) {
		return 0
	}
	return w.rows * w.cols
}

// MarkedCount 返回全部查看者累计已标记的帧数。
func (w *WatermarkTile) MarkedCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()

	total := 0
	for _, rec := range w.viewers {
		total += rec.marked
	}
	return total
}

// Snapshot 导出可恢复的序列编排状态。
func (w *WatermarkTile) Snapshot() WatermarkSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()

	viewers := make([]ViewerState, 0, len(w.order))
	var progress map[string]frameProgress
	for _, id := range w.order {
		rec, ok := w.viewers[id]
		if !ok {
			continue
		}
		viewers = append(viewers, ViewerState{
			ID:     rec.id,
			Seed:   rec.seed,
			Marked: rec.marked,
		})
		if rec.progress.valid {
			if progress == nil {
				progress = make(map[string]frameProgress, len(w.order))
			}
			progress[id] = rec.progress
		}
	}

	return WatermarkSnapshot{
		Rows:     w.rows,
		Cols:     w.cols,
		Safe:     w.safe,
		Viewers:  viewers,
		Active:   w.active,
		progress: progress,
	}
}

// Restore 从快照恢复序列编排状态。
func (w *WatermarkTile) Restore(s WatermarkSnapshot) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !validGrid(s.Rows, s.Cols) {
		return ErrSnapshotCorrupt
	}
	if validateSafeArea(s.Rows, s.Cols, s.Safe) != nil {
		return ErrSnapshotCorrupt
	}

	viewers := make(map[string]*viewerRecord, len(s.Viewers))
	order := make([]string, 0, len(s.Viewers))
	totalMarked := 0
	for _, state := range s.Viewers {
		if state.ID == "" || state.Marked < 0 {
			return ErrSnapshotCorrupt
		}
		if _, exists := viewers[state.ID]; exists {
			return ErrSnapshotCorrupt
		}
		if state.Marked > math.MaxInt-totalMarked {
			return ErrSnapshotCorrupt
		}
		totalMarked += state.Marked

		rec := &viewerRecord{
			id:     state.ID,
			seed:   state.Seed,
			marked: state.Marked,
		}
		if progress, ok := s.progress[state.ID]; ok {
			rec.progress = progress
		}
		viewers[state.ID] = rec
		order = append(order, state.ID)
	}
	if s.Active != "" {
		if _, ok := viewers[s.Active]; !ok {
			return ErrSnapshotCorrupt
		}
	}

	w.rows = s.Rows
	w.cols = s.Cols
	w.safe = s.Safe
	w.active = s.Active
	w.viewers = viewers
	w.order = order
	return nil
}

func validGrid(rows, cols int) bool {
	return rows >= 1 && rows <= MaxGridSide &&
		cols >= 1 && cols <= MaxGridSide
}

func fullSafeArea(rows, cols int) Rect {
	return Rect{
		X: 0,
		Y: 0,
		W: cols * TilePixels,
		H: rows * TilePixels,
	}
}

func validateSafeArea(rows, cols int, r Rect) error {
	if !validGrid(rows, cols) {
		return ErrSafeAreaOutOfBounds
	}

	gridWidth := cols * TilePixels
	gridHeight := rows * TilePixels
	if r.X < 0 || r.Y < 0 || r.X > gridWidth || r.Y > gridHeight {
		return ErrSafeAreaOutOfBounds
	}
	if r.W <= 0 || r.H <= 0 {
		return ErrSafeAreaTooSmall
	}
	if r.W > gridWidth-r.X || r.H > gridHeight-r.Y {
		return ErrSafeAreaOutOfBounds
	}
	if r.W < TilePixels || r.H < TilePixels {
		return ErrSafeAreaTooSmall
	}
	if _, _, _, _, ok := tileBounds(rows, cols, r); !ok {
		return ErrSafeAreaTooSmall
	}
	return nil
}

func tileBounds(rows, cols int, safe Rect) (minRow, minCol, maxRow, maxCol int, ok bool) {
	if !validGrid(rows, cols) || safe.W < TilePixels || safe.H < TilePixels {
		return 0, 0, 0, 0, false
	}

	gridWidth := cols * TilePixels
	gridHeight := rows * TilePixels
	if safe.X < 0 || safe.Y < 0 || safe.X > gridWidth || safe.Y > gridHeight ||
		safe.W > gridWidth-safe.X || safe.H > gridHeight-safe.Y {
		return 0, 0, 0, 0, false
	}

	right := safe.X + safe.W
	bottom := safe.Y + safe.H

	minCol = ceilDiv(safe.X, TilePixels)
	maxCol = right/TilePixels - 1
	minRow = ceilDiv(safe.Y, TilePixels)
	maxRow = bottom/TilePixels - 1

	if minCol < 0 {
		minCol = 0
	}
	if minRow < 0 {
		minRow = 0
	}
	if maxCol >= cols {
		maxCol = cols - 1
	}
	if maxRow >= rows {
		maxRow = rows - 1
	}
	if minCol > maxCol || minRow > maxRow {
		return 0, 0, 0, 0, false
	}
	return minRow, minCol, maxRow, maxCol, true
}

func ceilDiv(value, divisor int) int {
	if value <= 0 {
		return 0
	}
	return (value + divisor - 1) / divisor
}

func (w *WatermarkTile) tileFor(seed, frame uint64) (TileID, float64, bool) {
	minRow, minCol, maxRow, maxCol, ok := tileBounds(w.rows, w.cols, w.safe)
	if !ok {
		return TileID{}, 0, false
	}

	width := maxCol - minCol + 1
	count := (maxRow - minRow + 1) * width
	index := int(deriveValue(seed, frame, 0) % uint64(count))
	tile := TileID{
		Row: minRow + index/width,
		Col: minCol + index%width,
	}

	unit := float64(deriveValue(seed, frame, 1)>>11) / float64(uint64(1)<<53)
	opacity := MinOpacity + unit*(MaxOpacity-MinOpacity)
	if opacity < MinOpacity {
		opacity = MinOpacity
	} else if opacity > MaxOpacity {
		opacity = MaxOpacity
	}
	return tile, opacity, true
}

func deriveValue(seed, frame, stream uint64) uint64 {
	x := seed ^ mix64(frame+stream*0x9E3779B97F4A7C15)
	return mix64(x + stream*0xD6E8FEB86659FD93)
}

func mix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}
