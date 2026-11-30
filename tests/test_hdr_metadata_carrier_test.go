package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-game-c-07"
)

func newCarrier(maxPending, maxSEI int) *impl.HdrMetadata {
	return impl.NewHdrMetadata(impl.CarrierConfig{MaxPending: maxPending, MaxSEIBytes: maxSEI})
}

func TestParseStaticDecodesFields(t *testing.T) {
	h := newCarrier(4, 6)
	b := []byte{0x03, 0xE8, 0x01, 0xF4, 0x00, 0x01, 0x27, 0x10}
	info, err := h.ParseStatic(b)
	if err != nil {
		t.Fatalf("parse static: %v", err)
	}
	if info.MaxCLL != 1000 || info.MaxFALL != 500 {
		t.Fatalf("want cll=1000 fall=500, got cll=%d fall=%d", info.MaxCLL, info.MaxFALL)
	}
	if info.MinLum != 1 || info.MaxLum != 10000 {
		t.Fatalf("want lum 1..10000, got %d..%d", info.MinLum, info.MaxLum)
	}
	if info.Unknown {
		t.Fatalf("non-zero static metadata must not be marked unknown")
	}
}

func TestParseStaticRejectsBadLength(t *testing.T) {
	h := newCarrier(4, 6)
	_, err := h.ParseStatic([]byte{0x03, 0xE8, 0x01, 0xF4, 0x00, 0x01, 0x27})
	if !errors.Is(err, impl.ErrBadPayload) {
		t.Fatalf("want ErrBadPayload, got %v", err)
	}
}

func TestParseStaticRejectsFallAboveCLL(t *testing.T) {
	h := newCarrier(4, 6)
	b := []byte{0x00, 0xC8, 0x01, 0xF4, 0x00, 0x00, 0x27, 0x10}
	_, err := h.ParseStatic(b)
	if !errors.Is(err, impl.ErrStaticInconsistent) {
		t.Fatalf("want ErrStaticInconsistent, got %v", err)
	}
}

func TestParseDynamicDecodesFields(t *testing.T) {
	h := newCarrier(4, 6)
	info, err := h.ParseDynamic([]byte{0x03, 0xE8, 0x01, 0xF4})
	if err != nil {
		t.Fatalf("parse dynamic: %v", err)
	}
	if info.MaxSCL != 1000 || info.AvgRGB != 500 {
		t.Fatalf("want maxscl=1000 avg=500, got %d/%d", info.MaxSCL, info.AvgRGB)
	}
}

func TestParseDynamicRejectsBadLength(t *testing.T) {
	h := newCarrier(4, 6)
	_, err := h.ParseDynamic([]byte{0x03, 0xE8, 0x01})
	if !errors.Is(err, impl.ErrBadPayload) {
		t.Fatalf("want ErrBadPayload, got %v", err)
	}
}

func TestParseDynamicRejectsAvgAboveMaxSCL(t *testing.T) {
	h := newCarrier(4, 6)
	_, err := h.ParseDynamic([]byte{0x00, 0x64, 0x00, 0xC8})
	if !errors.Is(err, impl.ErrDynamicInconsistent) {
		t.Fatalf("want ErrDynamicInconsistent, got %v", err)
	}
}

func TestAttachRejectsDuplicateFrame(t *testing.T) {
	h := newCarrier(4, 6)
	info := impl.DynamicInfo{MaxSCL: 1000, AvgRGB: 500}
	if err := h.Attach(7, info); err != nil {
		t.Fatalf("first attach: %v", err)
	}
	if err := h.Attach(7, info); !errors.Is(err, impl.ErrDuplicateAttach) {
		t.Fatalf("want ErrDuplicateAttach, got %v", err)
	}
}

func TestAttachEnforcesPendingLimit(t *testing.T) {
	h := newCarrier(2, 6)
	for _, id := range []uint32{1, 2} {
		if err := h.Attach(id, impl.DynamicInfo{MaxSCL: 800, AvgRGB: 200}); err != nil {
			t.Fatalf("attach %d: %v", id, err)
		}
	}
	if err := h.Attach(3, impl.DynamicInfo{MaxSCL: 800, AvgRGB: 200}); !errors.Is(err, impl.ErrPendingFull) {
		t.Fatalf("want ErrPendingFull, got %v", err)
	}
	if got := h.Pending(); got != 2 {
		t.Fatalf("want 2 pending, got %d", got)
	}
}

func TestAttachEnforcesSEIBudget(t *testing.T) {
	small := newCarrier(4, 4)
	if err := small.Attach(1, impl.DynamicInfo{MaxSCL: 1000, AvgRGB: 100}); !errors.Is(err, impl.ErrSEIOverflow) {
		t.Fatalf("want ErrSEIOverflow, got %v", err)
	}
	exact := newCarrier(4, 6)
	if err := exact.Attach(1, impl.DynamicInfo{MaxSCL: 1000, AvgRGB: 100}); err != nil {
		t.Fatalf("attach with exact budget: %v", err)
	}
}

func TestBindKeyframeRejectsNonIDR(t *testing.T) {
	h := newCarrier(4, 6)
	if err := h.BindKeyframe(impl.KeyframeRef{FrameID: 7, IDR: false}); !errors.Is(err, impl.ErrNotKeyframe) {
		t.Fatalf("want ErrNotKeyframe, got %v", err)
	}
}

func TestBindKeyframeBindsPendingMetadata(t *testing.T) {
	h := newCarrier(4, 6)
	if err := h.Attach(7, impl.DynamicInfo{MaxSCL: 1000, AvgRGB: 500}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	if err := h.BindKeyframe(impl.KeyframeRef{FrameID: 7, IDR: true}); err != nil {
		t.Fatalf("bind: %v", err)
	}
	if got := h.BoundCount(); got != 1 {
		t.Fatalf("want 1 bound, got %d", got)
	}
	if got := h.Pending(); got != 0 {
		t.Fatalf("want 0 pending, got %d", got)
	}
	sei, ok := h.EmitKeyframeSEI(7)
	if !ok {
		t.Fatalf("bound keyframe must emit sei")
	}
	if len(sei) != 6 {
		t.Fatalf("want 6 sei bytes, got %d", len(sei))
	}
	if sei[0] != 0x06 || sei[1] != 0x02 || sei[2] != 0x03 || sei[3] != 0xE8 || sei[4] != 0x01 || sei[5] != 0xF4 {
		t.Fatalf("unexpected sei payload %v", sei)
	}
}

func TestDropFramesRemovesPendingMetadata(t *testing.T) {
	h := newCarrier(4, 6)
	if err := h.Attach(9, impl.DynamicInfo{MaxSCL: 700, AvgRGB: 300}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	if got := h.DropFrames([]uint32{9}); got != 0 {
		t.Fatalf("dropping pending frame must not count as orphan, got %d", got)
	}
	if got := h.Pending(); got != 0 {
		t.Fatalf("want 0 pending after drop, got %d", got)
	}
	if err := h.BindKeyframe(impl.KeyframeRef{FrameID: 9, IDR: true}); err != nil {
		t.Fatalf("bind without pending must be a no-op, got %v", err)
	}
	if got := h.BoundCount(); got != 0 {
		t.Fatalf("want 0 bound, got %d", got)
	}
}

func TestValidateFlagsLowBitDepth(t *testing.T) {
	h := newCarrier(4, 6)
	if err := h.SetStatic(impl.StaticInfo{MaxCLL: 1000, MaxFALL: 400, MinLum: 1, MaxLum: 10000}); err != nil {
		t.Fatalf("set static: %v", err)
	}
	issues := h.Validate(impl.CodecInfo{Name: "hevc", BitDepth: 8})
	if len(issues) != 1 || issues[0].Code != "depth-degraded" {
		t.Fatalf("want single depth-degraded issue, got %+v", issues)
	}
}

func TestValidateReportsDynamicAboveCLL(t *testing.T) {
	h := newCarrier(4, 6)
	if err := h.SetStatic(impl.StaticInfo{MaxCLL: 500, MaxFALL: 100, MinLum: 1, MaxLum: 10000}); err != nil {
		t.Fatalf("set static: %v", err)
	}
	if err := h.Attach(3, impl.DynamicInfo{MaxSCL: 1000, AvgRGB: 100}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	if err := h.BindKeyframe(impl.KeyframeRef{FrameID: 3, IDR: true}); err != nil {
		t.Fatalf("bind: %v", err)
	}
	issues := h.Validate(impl.CodecInfo{Name: "hevc", BitDepth: 10})
	if len(issues) != 1 || issues[0].Code != "dynamic-above-cll" {
		t.Fatalf("want single dynamic-above-cll issue, got %+v", issues)
	}
}

func TestSnapshotRestoreKeepsPendingAndBound(t *testing.T) {
	h := newCarrier(4, 6)
	if err := h.Attach(1, impl.DynamicInfo{MaxSCL: 900, AvgRGB: 400}); err != nil {
		t.Fatalf("attach 1: %v", err)
	}
	if err := h.Attach(2, impl.DynamicInfo{MaxSCL: 800, AvgRGB: 300}); err != nil {
		t.Fatalf("attach 2: %v", err)
	}
	if err := h.BindKeyframe(impl.KeyframeRef{FrameID: 1, IDR: true}); err != nil {
		t.Fatalf("bind 1: %v", err)
	}
	snap := h.Snapshot()
	restored := newCarrier(4, 6)
	if err := restored.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := restored.Pending(); got != 1 {
		t.Fatalf("want 1 pending after restore, got %d", got)
	}
	if got := restored.BoundCount(); got != 1 {
		t.Fatalf("want 1 bound after restore, got %d", got)
	}
	if _, ok := restored.EmitKeyframeSEI(1); !ok {
		t.Fatalf("restored bound keyframe must still emit sei")
	}
	if err := restored.BindKeyframe(impl.KeyframeRef{FrameID: 2, IDR: true}); err != nil {
		t.Fatalf("bind restored pending: %v", err)
	}
	if got := restored.BoundCount(); got != 2 {
		t.Fatalf("want 2 bound, got %d", got)
	}
}
