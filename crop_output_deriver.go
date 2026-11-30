package task

import (
	"errors"
	"sort"
	"sync"
)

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
	mu           sync.RWMutex
	cfg          DeriverConfig
	outputs      map[string]CropSpec
	pending      map[string]CropSpec
	pendingOrder []string
}

// NewCropOutputDeriver 创建派生器。
func NewCropOutputDeriver(cfg DeriverConfig) *CropWindow {
	return &CropWindow{
		cfg:     cfg,
		outputs: make(map[string]CropSpec),
		pending: make(map[string]CropSpec),
	}
}

// DefineOutput 定义一路输出及其裁剪窗。
func (d *CropWindow) DefineOutput(id string, spec CropSpec) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if id == "" {
		return ErrInvalidID
	}
	if _, ok := d.outputs[id]; ok {
		return ErrDuplicateOutput
	}
	if len(d.outputs) >= d.cfg.MaxOutputs {
		return ErrCapacityExceeded
	}
	aligned, err := alignSpec(spec, d.cfg.SourceWidth, d.cfg.SourceHeight)
	if err != nil {
		return err
	}
	d.outputs[id] = aligned
	return nil
}

// RemoveOutput 移除一路输出。
func (d *CropWindow) RemoveOutput(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if _, ok := d.outputs[id]; !ok {
		return ErrUnknownOutput
	}
	delete(d.outputs, id)
	if _, ok := d.pending[id]; ok {
		delete(d.pending, id)
		for i, pendingID := range d.pendingOrder {
			if pendingID == id {
				d.pendingOrder = append(d.pendingOrder[:i], d.pendingOrder[i+1:]...)
				break
			}
		}
	}
	return nil
}

// AlignSpec 按偶数与源边界规则归一裁剪窗。
func (d *CropWindow) AlignSpec(spec CropSpec) (CropSpec, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return alignSpec(spec, d.cfg.SourceWidth, d.cfg.SourceHeight)
}

// ApplyAtKeyframe 提交一次在下一个关键帧生效的窗变更。
func (d *CropWindow) ApplyAtKeyframe(id string, spec CropSpec) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if _, ok := d.outputs[id]; !ok {
		return ErrUnknownOutput
	}
	aligned, err := alignSpec(spec, d.cfg.SourceWidth, d.cfg.SourceHeight)
	if err != nil {
		return err
	}
	if current, ok := d.pending[id]; ok && current == aligned {
		return nil
	}
	if _, ok := d.pending[id]; !ok {
		d.pendingOrder = append(d.pendingOrder, id)
	}
	d.pending[id] = aligned
	return nil
}

// Derive 为一帧源数据派生全部输出的裁剪结果。
func (d *CropWindow) Derive(frame Frame) ([]CropOut, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if frame.Width != d.cfg.SourceWidth || frame.Height != d.cfg.SourceHeight {
		return nil, ErrSourceMismatch
	}

	if frame.Keyframe && len(d.pending) > 0 {
		for _, id := range d.pendingOrder {
			spec, ok := d.pending[id]
			if !ok {
				continue
			}
			if _, defined := d.outputs[id]; defined {
				d.outputs[id] = spec
			}
		}
		d.pending = make(map[string]CropSpec)
		d.pendingOrder = nil
	}

	ids := make([]string, 0, len(d.outputs))
	for id := range d.outputs {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	outs := make([]CropOut, 0, len(ids))
	for _, id := range ids {
		outs = append(outs, CropOut{
			OutputID: id,
			FrameID:  frame.ID,
			SrcGen:   frame.Gen,
			Spec:     d.outputs[id],
		})
	}
	return outs, nil
}

// SetMaxOutputs 调整输出路数上限。
func (d *CropWindow) SetMaxOutputs(n int) error {
	if n <= 0 {
		return ErrInvalidCapacity
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cfg.MaxOutputs = n
	return nil
}

// PendingChanges 返回待生效的窗变更数。
func (d *CropWindow) PendingChanges() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.pending)
}

// OutputIDs 返回当前已定义输出的标识，按字典序排列。
func (d *CropWindow) OutputIDs() []string {
	d.mu.RLock()
	defer d.mu.RUnlock()

	ids := make([]string, 0, len(d.outputs))
	for id := range d.outputs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Snapshot 导出当前状态。
func (d *CropWindow) Snapshot() DeriverSnapshot {
	d.mu.RLock()
	defer d.mu.RUnlock()

	outputs := make(map[string]CropSpec, len(d.outputs))
	for id, spec := range d.outputs {
		outputs[id] = spec
	}
	pending := make(map[string]CropSpec, len(d.pending))
	for id, spec := range d.pending {
		pending[id] = spec
	}
	return DeriverSnapshot{
		SourceWidth:  d.cfg.SourceWidth,
		SourceHeight: d.cfg.SourceHeight,
		MaxOutputs:   d.cfg.MaxOutputs,
		Outputs:      outputs,
		Pending:      pending,
	}
}

// Restore 从快照恢复状态。
func (d *CropWindow) Restore(s DeriverSnapshot) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if s.SourceWidth <= 0 || s.SourceHeight <= 0 || s.MaxOutputs <= 0 {
		return ErrSnapshotInvalid
	}

	outputs := make(map[string]CropSpec, len(s.Outputs))
	for id, spec := range s.Outputs {
		if id == "" {
			return ErrSnapshotInvalid
		}
		aligned, err := alignSpec(spec, s.SourceWidth, s.SourceHeight)
		if err != nil {
			return ErrSnapshotInvalid
		}
		outputs[id] = aligned
	}

	pending := make(map[string]CropSpec, len(s.Pending))
	pendingIDs := make([]string, 0, len(s.Pending))
	for id, spec := range s.Pending {
		if _, ok := outputs[id]; !ok {
			return ErrSnapshotInvalid
		}
		aligned, err := alignSpec(spec, s.SourceWidth, s.SourceHeight)
		if err != nil {
			return ErrSnapshotInvalid
		}
		pending[id] = aligned
		pendingIDs = append(pendingIDs, id)
	}
	sort.Strings(pendingIDs)

	d.cfg = DeriverConfig{
		SourceWidth:  s.SourceWidth,
		SourceHeight: s.SourceHeight,
		MaxOutputs:   s.MaxOutputs,
	}
	d.outputs = outputs
	d.pending = pending
	d.pendingOrder = pendingIDs
	return nil
}

func alignSpec(spec CropSpec, sourceWidth, sourceHeight int) (CropSpec, error) {
	if spec.X < 0 || spec.Y < 0 || spec.W <= 0 || spec.H <= 0 {
		return CropSpec{}, ErrSpecOutOfRange
	}
	if spec.X >= sourceWidth || spec.Y >= sourceHeight {
		return CropSpec{}, ErrSpecOutOfRange
	}

	x := spec.X
	if x%2 != 0 {
		x++
	}
	y := spec.Y
	if y%2 != 0 {
		y++
	}
	if x >= sourceWidth || y >= sourceHeight {
		return CropSpec{}, ErrSpecOutOfRange
	}

	w := spec.W
	if available := sourceWidth - x; w > available {
		w = available
	}
	h := spec.H
	if available := sourceHeight - y; h > available {
		h = available
	}

	w &^= 1
	h &^= 1
	if w < 2 || h < 2 {
		return CropSpec{}, ErrSpecOutOfRange
	}

	return CropSpec{X: x, Y: y, W: w, H: h}, nil
}
