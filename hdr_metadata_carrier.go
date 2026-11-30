package task

import (
	"encoding/binary"
	"errors"
	"sort"
	"sync"
)

var (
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

const (
	// 单条动态元数据 SEI 载荷固定 6 字节：2 字节头加 4 字节负载。
	seiPayloadLen = 6
	seiHeader0    = 0x06
	seiHeader1    = 0x02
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
	mu sync.Mutex

	cfg         CarrierConfig
	static      StaticInfo
	hasStatic   bool
	pending     map[uint32]DynamicInfo
	bound       map[uint32]DynamicInfo
	fallback    FallbackPolicy
	hasFallback bool
	orphans     int
}

// NewHdrMetadata 创建承载器。
func NewHdrMetadata(cfg CarrierConfig) *HdrMetadata {
	return &HdrMetadata{
		cfg:     cfg,
		pending: make(map[uint32]DynamicInfo),
		bound:   make(map[uint32]DynamicInfo),
	}
}

// checkStatic 复用静态元数据一致性判断：MaxCLL 非零时 MaxFALL 不得大于它；
// MaxCLL 与 MaxFALL 同时为 0 视为未知，合法且不抬高默认值。
func checkStatic(info StaticInfo) error {
	if info.MaxCLL != 0 && info.MaxFALL > info.MaxCLL {
		return ErrStaticInconsistent
	}
	return nil
}

// checkDynamic 复用动态元数据一致性判断：AvgRGB 不得大于 MaxSCL。
func checkDynamic(info DynamicInfo) error {
	if info.AvgRGB > info.MaxSCL {
		return ErrDynamicInconsistent
	}
	return nil
}

// normalizeStatic 按未知规则落定 Unknown 标记，不改动任何数值字段。
func normalizeStatic(info StaticInfo) StaticInfo {
	info.Unknown = info.MaxCLL == 0 && info.MaxFALL == 0
	return info
}

// ParseStatic 解析静态元数据负载。
func (h *HdrMetadata) ParseStatic(b []byte) (StaticInfo, error) {
	if len(b) != 8 {
		return StaticInfo{}, ErrBadPayload
	}
	info := StaticInfo{
		MaxCLL:  binary.BigEndian.Uint16(b[0:2]),
		MaxFALL: binary.BigEndian.Uint16(b[2:4]),
		MinLum:  binary.BigEndian.Uint16(b[4:6]),
		MaxLum:  binary.BigEndian.Uint16(b[6:8]),
	}
	if err := checkStatic(info); err != nil {
		return StaticInfo{}, err
	}
	return normalizeStatic(info), nil
}

// ParseDynamic 解析动态元数据负载。
func (h *HdrMetadata) ParseDynamic(b []byte) (DynamicInfo, error) {
	if len(b) != 4 {
		return DynamicInfo{}, ErrBadPayload
	}
	info := DynamicInfo{
		MaxSCL: binary.BigEndian.Uint16(b[0:2]),
		AvgRGB: binary.BigEndian.Uint16(b[2:4]),
	}
	if err := checkDynamic(info); err != nil {
		return DynamicInfo{}, err
	}
	return info, nil
}

// SetStatic 设置当前生效的静态元数据。
func (h *HdrMetadata) SetStatic(info StaticInfo) error {
	if err := checkStatic(info); err != nil {
		return err
	}
	info = normalizeStatic(info)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.static = info
	h.hasStatic = true
	return nil
}

// Attach 把动态元数据挂到指定帧上等待绑定。
func (h *HdrMetadata) Attach(frameID uint32, info DynamicInfo) error {
	if h.cfg.MaxSEIBytes < seiPayloadLen {
		return ErrSEIOverflow
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.pending[frameID]; ok {
		return ErrDuplicateAttach
	}
	if _, ok := h.bound[frameID]; ok {
		return ErrDuplicateAttach
	}
	if len(h.pending) >= h.cfg.MaxPending {
		return ErrPendingFull
	}
	h.pending[frameID] = info
	return nil
}

// BindKeyframe 在关键帧上绑定待发元数据。
func (h *HdrMetadata) BindKeyframe(kf KeyframeRef) error {
	if !kf.IDR {
		return ErrNotKeyframe
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	info, ok := h.pending[kf.FrameID]
	if !ok {
		return nil
	}
	delete(h.pending, kf.FrameID)
	h.bound[kf.FrameID] = info
	return nil
}

// DropFrames 清理被丢弃帧上的元数据，返回清理掉的绑定数。
func (h *HdrMetadata) DropFrames(ids []uint32) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	cleared := 0
	for _, id := range ids {
		delete(h.pending, id)
		if _, ok := h.bound[id]; ok {
			delete(h.bound, id)
			cleared++
			h.orphans++
		}
	}
	return cleared
}

// Validate 校验元数据与编码参数的一致性。
func (h *HdrMetadata) Validate(codec CodecInfo) []Issue {
	h.mu.Lock()
	defer h.mu.Unlock()

	var issues []Issue

	if !h.hasStatic {
		issues = append(issues, Issue{
			Code:    "static-missing",
			Message: "static HDR metadata is not set",
		})
	}

	if codec.BitDepth < 10 {
		issues = append(issues, Issue{
			Code:    "depth-degraded",
			Message: "bit depth below 10, HDR output degraded",
		})
	}

	if h.hasStatic {
		ids := make([]uint32, 0, len(h.bound))
		for id := range h.bound {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			if h.bound[id].MaxSCL > h.static.MaxCLL {
				issues = append(issues, Issue{
					Code:    "dynamic-above-cll",
					Message: "bound dynamic MaxSCL exceeds static MaxCLL",
				})
			}
		}
	}

	return issues
}

// SetFallback 设置降级策略。
func (h *HdrMetadata) SetFallback(f FallbackPolicy) error {
	if f.Mode != FallbackStrip && f.Mode != FallbackPass {
		return ErrInvalidFallback
	}
	if f.MaxFrames < 1 {
		return ErrInvalidFallback
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fallback = f
	h.hasFallback = true
	return nil
}

// Pending 返回待绑定元数据条数。
func (h *HdrMetadata) Pending() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.pending)
}

// BoundCount 返回已绑定元数据条数。
func (h *HdrMetadata) BoundCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.bound)
}

// Orphans 返回因关键帧被丢弃而清理掉的绑定数。
func (h *HdrMetadata) Orphans() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.orphans
}

// EmitKeyframeSEI 返回该帧可发出的动态元数据 SEI 负载。
func (h *HdrMetadata) EmitKeyframeSEI(frameID uint32) ([]byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	info, ok := h.bound[frameID]
	if !ok {
		return nil, false
	}
	payload := make([]byte, seiPayloadLen)
	payload[0] = seiHeader0
	payload[1] = seiHeader1
	binary.BigEndian.PutUint16(payload[2:4], info.MaxSCL)
	binary.BigEndian.PutUint16(payload[4:6], info.AvgRGB)
	return payload, true
}

// Snapshot 导出当前状态。
func (h *HdrMetadata) Snapshot() CarrierSnapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	return CarrierSnapshot{
		Static:      h.static,
		HasStatic:   h.hasStatic,
		Pending:     cloneDynamicMap(h.pending),
		Bound:       cloneDynamicMap(h.bound),
		Fallback:    h.fallback,
		HasFallback: h.hasFallback,
		Orphans:     h.orphans,
	}
}

// Restore 从快照恢复状态。
func (h *HdrMetadata) Restore(s CarrierSnapshot) error {
	pending, err := validateSnapshotMap(s.Pending)
	if err != nil {
		return err
	}
	bound, err := validateSnapshotMap(s.Bound)
	if err != nil {
		return err
	}
	if err := checkStatic(s.Static); err != nil {
		return ErrSnapshotInvalid
	}
	if s.HasFallback {
		if s.Fallback.Mode != FallbackStrip && s.Fallback.Mode != FallbackPass {
			return ErrSnapshotInvalid
		}
		if s.Fallback.MaxFrames < 1 {
			return ErrSnapshotInvalid
		}
	}
	if s.Orphans < 0 {
		return ErrSnapshotInvalid
	}

	static := normalizeStatic(s.Static)

	h.mu.Lock()
	defer h.mu.Unlock()
	h.static = static
	h.hasStatic = s.HasStatic
	h.pending = pending
	h.bound = bound
	h.fallback = s.Fallback
	h.hasFallback = s.HasFallback
	h.orphans = s.Orphans
	return nil
}

// cloneDynamicMap 深拷贝挂起/绑定表，隔离快照与内部状态。
func cloneDynamicMap(src map[uint32]DynamicInfo) map[uint32]DynamicInfo {
	dst := make(map[uint32]DynamicInfo, len(src))
	for id, info := range src {
		dst[id] = info
	}
	return dst
}

// validateSnapshotMap 在加锁前完成快照表校验与深拷贝，
// 保证恢复失败时当前状态完全不被改动。
func validateSnapshotMap(src map[uint32]DynamicInfo) (map[uint32]DynamicInfo, error) {
	if src == nil {
		return nil, ErrSnapshotInvalid
	}
	return cloneDynamicMap(src), nil
}
