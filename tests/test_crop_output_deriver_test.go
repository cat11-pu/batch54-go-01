package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-game-c-08"
)

func newDeriver(maxOutputs int) *impl.CropWindow {
	return impl.NewCropOutputDeriver(impl.DeriverConfig{
		SourceWidth:  1920,
		SourceHeight: 1080,
		MaxOutputs:   maxOutputs,
	})
}

func idrFrame(id uint32, gen uint64) impl.Frame {
	return impl.Frame{ID: id, Keyframe: true, Width: 1920, Height: 1080, Gen: gen}
}

func TestDefineOutputStoresAlignedSpec(t *testing.T) {
	d := newDeriver(4)
	if err := d.DefineOutput("a", impl.CropSpec{X: 3, Y: 5, W: 100, H: 200}); err != nil {
		t.Fatalf("define: %v", err)
	}
	outs, err := d.Derive(idrFrame(7, 1))
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(outs) != 1 {
		t.Fatalf("want 1 output, got %d", len(outs))
	}
	if outs[0].OutputID != "a" || outs[0].FrameID != 7 {
		t.Fatalf("unexpected output header %+v", outs[0])
	}
	want := impl.CropSpec{X: 4, Y: 6, W: 100, H: 200}
	if outs[0].Spec != want {
		t.Fatalf("want %+v, got %+v", want, outs[0].Spec)
	}
}

func TestDefineOutputRejectsEmptyID(t *testing.T) {
	d := newDeriver(4)
	err := d.DefineOutput("", impl.CropSpec{X: 0, Y: 0, W: 100, H: 100})
	if !errors.Is(err, impl.ErrInvalidID) {
		t.Fatalf("want ErrInvalidID, got %v", err)
	}
}

func TestDefineOutputRejectsDuplicateID(t *testing.T) {
	d := newDeriver(4)
	spec := impl.CropSpec{X: 0, Y: 0, W: 100, H: 100}
	if err := d.DefineOutput("a", spec); err != nil {
		t.Fatalf("first define: %v", err)
	}
	if err := d.DefineOutput("a", spec); !errors.Is(err, impl.ErrDuplicateOutput) {
		t.Fatalf("want ErrDuplicateOutput, got %v", err)
	}
}

func TestAlignSpecClampsToSourceWidth(t *testing.T) {
	d := newDeriver(4)
	got, err := d.AlignSpec(impl.CropSpec{X: 1900, Y: 0, W: 100, H: 100})
	if err != nil {
		t.Fatalf("align: %v", err)
	}
	want := impl.CropSpec{X: 1900, Y: 0, W: 20, H: 100}
	if got != want {
		t.Fatalf("want %+v, got %+v", want, got)
	}
}

func TestAlignSpecRejectsOutOfSource(t *testing.T) {
	d := newDeriver(4)
	_, err := d.AlignSpec(impl.CropSpec{X: 1920, Y: 0, W: 10, H: 10})
	if !errors.Is(err, impl.ErrSpecOutOfRange) {
		t.Fatalf("want ErrSpecOutOfRange, got %v", err)
	}
}

func TestAlignSpecRejectsNonPositiveSize(t *testing.T) {
	d := newDeriver(4)
	if _, err := d.AlignSpec(impl.CropSpec{X: 0, Y: 0, W: 0, H: 100}); !errors.Is(err, impl.ErrSpecOutOfRange) {
		t.Fatalf("zero width: want ErrSpecOutOfRange, got %v", err)
	}
	if _, err := d.AlignSpec(impl.CropSpec{X: 0, Y: 0, W: 100, H: -2}); !errors.Is(err, impl.ErrSpecOutOfRange) {
		t.Fatalf("negative height: want ErrSpecOutOfRange, got %v", err)
	}
}

func TestRemoveOutputRejectsUnknown(t *testing.T) {
	d := newDeriver(4)
	if err := d.RemoveOutput("ghost"); !errors.Is(err, impl.ErrUnknownOutput) {
		t.Fatalf("want ErrUnknownOutput, got %v", err)
	}
}

func TestRemoveOutputStopsDerive(t *testing.T) {
	d := newDeriver(4)
	if err := d.DefineOutput("a", impl.CropSpec{X: 0, Y: 0, W: 100, H: 100}); err != nil {
		t.Fatalf("define a: %v", err)
	}
	if err := d.DefineOutput("b", impl.CropSpec{X: 100, Y: 0, W: 100, H: 100}); err != nil {
		t.Fatalf("define b: %v", err)
	}
	if err := d.RemoveOutput("a"); err != nil {
		t.Fatalf("remove a: %v", err)
	}
	outs, err := d.Derive(idrFrame(3, 1))
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(outs) != 1 || outs[0].OutputID != "b" {
		t.Fatalf("want only output b, got %+v", outs)
	}
	ids := d.OutputIDs()
	if len(ids) != 1 || ids[0] != "b" {
		t.Fatalf("want [b], got %v", ids)
	}
}

func TestSetMaxOutputsRejectsNonPositive(t *testing.T) {
	d := newDeriver(4)
	if err := d.SetMaxOutputs(0); !errors.Is(err, impl.ErrInvalidCapacity) {
		t.Fatalf("want ErrInvalidCapacity, got %v", err)
	}
}

func TestApplyAtKeyframeAlignsSpec(t *testing.T) {
	d := newDeriver(4)
	if err := d.DefineOutput("a", impl.CropSpec{X: 0, Y: 0, W: 100, H: 100}); err != nil {
		t.Fatalf("define: %v", err)
	}
	if err := d.ApplyAtKeyframe("a", impl.CropSpec{X: 3, Y: 3, W: 200, H: 200}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := d.PendingChanges(); got != 1 {
		t.Fatalf("want 1 pending change, got %d", got)
	}
	outs, err := d.Derive(idrFrame(5, 2))
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	want := impl.CropSpec{X: 4, Y: 4, W: 200, H: 200}
	if len(outs) != 1 || outs[0].Spec != want {
		t.Fatalf("want %+v, got %+v", want, outs)
	}
	if got := d.PendingChanges(); got != 0 {
		t.Fatalf("pending must be drained at keyframe, got %d", got)
	}
}

func TestApplySameSpecTwiceIsIdempotent(t *testing.T) {
	d := newDeriver(4)
	if err := d.DefineOutput("a", impl.CropSpec{X: 0, Y: 0, W: 100, H: 100}); err != nil {
		t.Fatalf("define: %v", err)
	}
	spec := impl.CropSpec{X: 10, Y: 10, W: 300, H: 300}
	if err := d.ApplyAtKeyframe("a", spec); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if err := d.ApplyAtKeyframe("a", spec); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if got := d.PendingChanges(); got != 1 {
		t.Fatalf("repeated apply must not stack, got %d", got)
	}
	if _, err := d.Derive(idrFrame(1, 1)); err != nil {
		t.Fatalf("derive: %v", err)
	}
	outs, err := d.Derive(idrFrame(2, 1))
	if err != nil {
		t.Fatalf("derive again: %v", err)
	}
	if len(outs) != 1 || outs[0].Spec != spec {
		t.Fatalf("want spec %+v, got %+v", spec, outs)
	}
}

func TestApplyAtKeyframeRejectsUnknownOutput(t *testing.T) {
	d := newDeriver(4)
	err := d.ApplyAtKeyframe("ghost", impl.CropSpec{X: 0, Y: 0, W: 100, H: 100})
	if !errors.Is(err, impl.ErrUnknownOutput) {
		t.Fatalf("want ErrUnknownOutput, got %v", err)
	}
}

func TestDeriveRejectsSourceMismatch(t *testing.T) {
	d := newDeriver(4)
	if err := d.DefineOutput("a", impl.CropSpec{X: 0, Y: 0, W: 100, H: 100}); err != nil {
		t.Fatalf("define: %v", err)
	}
	bad := impl.Frame{ID: 3, Keyframe: true, Width: 1280, Height: 720, Gen: 1}
	if _, err := d.Derive(bad); !errors.Is(err, impl.ErrSourceMismatch) {
		t.Fatalf("want ErrSourceMismatch, got %v", err)
	}
}

func TestDeriveSharesSourceGeneration(t *testing.T) {
	d := newDeriver(4)
	if err := d.DefineOutput("a", impl.CropSpec{X: 0, Y: 0, W: 100, H: 100}); err != nil {
		t.Fatalf("define a: %v", err)
	}
	if err := d.DefineOutput("b", impl.CropSpec{X: 200, Y: 0, W: 100, H: 100}); err != nil {
		t.Fatalf("define b: %v", err)
	}
	outs, err := d.Derive(idrFrame(9, 42))
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(outs) != 2 {
		t.Fatalf("want 2 outputs, got %d", len(outs))
	}
	for _, out := range outs {
		if out.FrameID != 9 || out.SrcGen != 42 {
			t.Fatalf("outputs must share frame/gen, got %+v", out)
		}
	}
	if outs[0].OutputID != "a" || outs[1].OutputID != "b" {
		t.Fatalf("outputs must be sorted by id, got %+v", outs)
	}
}

func TestSnapshotRestoreKeepsPendingChanges(t *testing.T) {
	d := newDeriver(4)
	if err := d.DefineOutput("a", impl.CropSpec{X: 0, Y: 0, W: 100, H: 100}); err != nil {
		t.Fatalf("define: %v", err)
	}
	if err := d.ApplyAtKeyframe("a", impl.CropSpec{X: 10, Y: 10, W: 300, H: 300}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	snap := d.Snapshot()
	fresh := newDeriver(4)
	if err := fresh.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := fresh.PendingChanges(); got != 1 {
		t.Fatalf("want 1 pending after restore, got %d", got)
	}
	outs, err := fresh.Derive(idrFrame(4, 1))
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	want := impl.CropSpec{X: 10, Y: 10, W: 300, H: 300}
	if len(outs) != 1 || outs[0].Spec != want {
		t.Fatalf("want %+v, got %+v", want, outs)
	}
}
