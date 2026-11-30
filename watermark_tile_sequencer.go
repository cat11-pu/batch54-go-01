package task

import "errors"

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
	errNotImplemented = errors.New("not implemented")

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
}

// WatermarkTile 按查看者种子与帧号编排水印瓦片。
type WatermarkTile struct {
	rows   int
	cols   int
	safe   Rect
	active string
}

// NewWatermarkTile 构造一个默认 8x8 网格的编排器。
func NewWatermarkTile() *WatermarkTile {
	return &WatermarkTile{}
}

// SetGrid 设置瓦片网格的行列数。
func (w *WatermarkTile) SetGrid(rows, cols int) error {
	return errNotImplemented
}

// Grid 返回当前网格的行列数。
func (w *WatermarkTile) Grid() (int, int) {
	return 0, 0
}

// SetViewer 登记查看者及其种子并切换为当前查看者。
func (w *WatermarkTile) SetViewer(id string, seed uint64) error {
	return errNotImplemented
}

// ViewerSeed 返回查看者已登记的种子。
func (w *WatermarkTile) ViewerSeed(id string) (uint64, bool) {
	return 0, false
}

// ActiveViewer 返回当前查看者标识。
func (w *WatermarkTile) ActiveViewer() string {
	return ""
}

// MarkFor 返回指定帧应当使用的水印瓦片与透明度。
func (w *WatermarkTile) MarkFor(frameIdx uint64) (MarkSpec, error) {
	return MarkSpec{}, errNotImplemented
}

// ExtractableSequence 返回从第 0 帧起连续 n 帧的瓦片序列。
func (w *WatermarkTile) ExtractableSequence(n int) []TileID {
	return nil
}

// Verify 核对一组样本是否与查看者的序列前缀一致。
func (w *WatermarkTile) Verify(samples []TileID, viewer string) bool {
	return false
}

// SetSafeArea 设置水印允许落入的安全区。
func (w *WatermarkTile) SetSafeArea(r Rect) error {
	return errNotImplemented
}

// SafeArea 返回当前安全区。
func (w *WatermarkTile) SafeArea() Rect {
	return Rect{}
}

// TileCount 返回网格的瓦片总数。
func (w *WatermarkTile) TileCount() int {
	return 0
}

// MarkedCount 返回全部查看者累计已标记的帧数。
func (w *WatermarkTile) MarkedCount() int {
	return 0
}

// Snapshot 导出可恢复的序列编排状态。
func (w *WatermarkTile) Snapshot() WatermarkSnapshot {
	return WatermarkSnapshot{}
}

// Restore 从快照恢复序列编排状态。
func (w *WatermarkTile) Restore(s WatermarkSnapshot) error {
	return errNotImplemented
}
