package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrBadPayload          = errors.New("payload length invalid")
	ErrStaticInconsistent  = errors.New("static metadata inconsistent")
	ErrDynamicInconsistent = errors.New("dynamic metadata inconsistent")
	ErrDuplicateAttach     = errors.New("frame already carries metadata")
	ErrPendingFull         = errors.New("pending metadata limit reached")
	ErrSEIOverflow         = errors.New("sei payload exceeds limit")
	ErrNotKeyframe         = errors.New("metadata requires idr keyframe")
	ErrInvalidFallback     = errors.New("invalid fallback policy")
	ErrSnapshotInvalid     = errors.New("snapshot invalid")
)

// StaticInfo 表示解析后的静态 HDR 元数据。
type StaticInfo struct {
	MaxCLL  uint16
	MaxFALL uint16
	MinLum  uint16
	MaxLum  uint16
	Unknown bool
}

// DynamicInfo 表示解析后的单帧动态 HDR 元数据。
type DynamicInfo struct {
	MaxSCL uint16
	AvgRGB uint16
}

// KeyframeRef 描述一个到达的关键帧。
type KeyframeRef struct {
	FrameID uint32
	IDR     bool
}

// CodecInfo 描述当前编码参数。
type CodecInfo struct {
	Name     string
	BitDepth int
}

// Issue 表示一次一致性校验发现的问题。
type Issue struct {
	Code    string
	Message string
}

// 降级策略取值。
const (
	FallbackStrip = "strip"
	FallbackPass  = "pass"
)

// FallbackPolicy 描述元数据缺失时的降级方式。
type FallbackPolicy struct {
	Mode      string
	MaxFrames int
}

// CarrierConfig 描述承载器的容量约束。
type CarrierConfig struct {
	MaxPending  int
	MaxSEIBytes int
}

// CarrierSnapshot 是承载器某一时刻的完整状态。
type CarrierSnapshot struct {
	Static      StaticInfo
	HasStatic   bool
	Pending     map[uint32]DynamicInfo
	Bound       map[uint32]DynamicInfo
	Fallback    FallbackPolicy
	HasFallback bool
	Orphans     int
}

// HdrMetadata 在转封装链路中承载 HDR 元数据。
type HdrMetadata struct {
	cfg CarrierConfig
}

// NewHdrMetadata 创建承载器。
func NewHdrMetadata(cfg CarrierConfig) *HdrMetadata {
	return &HdrMetadata{cfg: cfg}
}

// ParseStatic 解析静态元数据负载。
func (h *HdrMetadata) ParseStatic(b []byte) (StaticInfo, error) {
	return StaticInfo{}, errNotImplemented
}

// ParseDynamic 解析动态元数据负载。
func (h *HdrMetadata) ParseDynamic(b []byte) (DynamicInfo, error) {
	return DynamicInfo{}, errNotImplemented
}

// SetStatic 设置当前生效的静态元数据。
func (h *HdrMetadata) SetStatic(info StaticInfo) error {
	return errNotImplemented
}

// Attach 把动态元数据挂到指定帧上等待绑定。
func (h *HdrMetadata) Attach(frameID uint32, info DynamicInfo) error {
	return errNotImplemented
}

// BindKeyframe 在关键帧上绑定待发元数据。
func (h *HdrMetadata) BindKeyframe(kf KeyframeRef) error {
	return errNotImplemented
}

// DropFrames 清理被丢弃帧上的元数据，返回清理掉的绑定数。
func (h *HdrMetadata) DropFrames(ids []uint32) int {
	return 0
}

// Validate 校验元数据与编码参数的一致性。
func (h *HdrMetadata) Validate(codec CodecInfo) []Issue {
	return nil
}

// SetFallback 设置降级策略。
func (h *HdrMetadata) SetFallback(f FallbackPolicy) error {
	return errNotImplemented
}

// Pending 返回待绑定元数据条数。
func (h *HdrMetadata) Pending() int {
	return 0
}

// BoundCount 返回已绑定元数据条数。
func (h *HdrMetadata) BoundCount() int {
	return 0
}

// Orphans 返回因关键帧被丢弃而清理掉的绑定数。
func (h *HdrMetadata) Orphans() int {
	return 0
}

// EmitKeyframeSEI 返回该帧可发出的动态元数据 SEI 负载。
func (h *HdrMetadata) EmitKeyframeSEI(frameID uint32) ([]byte, bool) {
	return nil, false
}

// Snapshot 导出当前状态。
func (h *HdrMetadata) Snapshot() CarrierSnapshot {
	return CarrierSnapshot{}
}

// Restore 从快照恢复状态。
func (h *HdrMetadata) Restore(s CarrierSnapshot) error {
	return errNotImplemented
}
