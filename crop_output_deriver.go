package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidID        = errors.New("invalid output id")
	ErrDuplicateOutput  = errors.New("output already defined")
	ErrUnknownOutput    = errors.New("unknown output")
	ErrSpecOutOfRange   = errors.New("crop spec out of range")
	ErrCapacityExceeded = errors.New("output capacity exceeded")
	ErrInvalidCapacity  = errors.New("invalid capacity")
	ErrSourceMismatch   = errors.New("source dimension mismatch")
	ErrSnapshotInvalid  = errors.New("snapshot invalid")
)

// CropSpec 描述一路裁剪窗。
type CropSpec struct {
	X int
	Y int
	W int
	H int
}

// Frame 描述一路源帧。
type Frame struct {
	ID       uint32
	Keyframe bool
	Width    int
	Height   int
	Gen      uint64
}

// CropOut 描述一帧裁剪输出。
type CropOut struct {
	OutputID string
	FrameID  uint32
	SrcGen   uint64
	Spec     CropSpec
}

// DeriverConfig 描述派生器的源尺寸与输出路数上限。
type DeriverConfig struct {
	SourceWidth  int
	SourceHeight int
	MaxOutputs   int
}

// DeriverSnapshot 是派生器某一时刻的完整状态。
type DeriverSnapshot struct {
	SourceWidth  int
	SourceHeight int
	MaxOutputs   int
	Outputs      map[string]CropSpec
	Pending      map[string]CropSpec
}

// CropWindow 从一路源帧派生多路裁剪输出。
type CropWindow struct {
	cfg DeriverConfig
}

// NewCropOutputDeriver 创建派生器。
func NewCropOutputDeriver(cfg DeriverConfig) *CropWindow {
	return &CropWindow{cfg: cfg}
}

// DefineOutput 定义一路输出及其裁剪窗。
func (d *CropWindow) DefineOutput(id string, spec CropSpec) error {
	return errNotImplemented
}

// RemoveOutput 移除一路输出。
func (d *CropWindow) RemoveOutput(id string) error {
	return errNotImplemented
}

// AlignSpec 按偶数与源边界规则归一裁剪窗。
func (d *CropWindow) AlignSpec(spec CropSpec) (CropSpec, error) {
	return CropSpec{}, errNotImplemented
}

// ApplyAtKeyframe 提交一次在下一个关键帧生效的窗变更。
func (d *CropWindow) ApplyAtKeyframe(id string, spec CropSpec) error {
	return errNotImplemented
}

// Derive 为一帧源数据派生全部输出的裁剪结果。
func (d *CropWindow) Derive(frame Frame) ([]CropOut, error) {
	return nil, errNotImplemented
}

// SetMaxOutputs 调整输出路数上限。
func (d *CropWindow) SetMaxOutputs(n int) error {
	return errNotImplemented
}

// PendingChanges 返回待生效的窗变更数。
func (d *CropWindow) PendingChanges() int {
	return 0
}

// OutputIDs 返回当前已定义输出的标识，按字典序排列。
func (d *CropWindow) OutputIDs() []string {
	return nil
}

// Snapshot 导出当前状态。
func (d *CropWindow) Snapshot() DeriverSnapshot {
	return DeriverSnapshot{}
}

// Restore 从快照恢复状态。
func (d *CropWindow) Restore(s DeriverSnapshot) error {
	return errNotImplemented
}
