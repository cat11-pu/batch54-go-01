package task

import (
	"errors"
	"math"
	"strings"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-08"
)

func standardMaterial() impl.Material {
	return impl.Material{
		Name:         "standard",
		AlbedoBits:   32,
		NormalBits:   32,
		RoughBits:    8,
		MetalBits:    8,
		EmissiveBits: 24,
	}
}

func angleBetween(a, b impl.Vec3) float64 {
	dot := a.X*b.X + a.Y*b.Y + a.Z*b.Z
	la := math.Sqrt(a.X*a.X + a.Y*a.Y + a.Z*a.Z)
	lb := math.Sqrt(b.X*b.X + b.Y*b.Y + b.Z*b.Z)
	if la == 0 || lb == 0 {
		return math.Pi
	}
	c := dot / (la * lb)
	if c > 1 {
		c = 1
	}
	if c < -1 {
		c = -1
	}
	return math.Acos(c)
}

func containsIssue(issues []string, want string) bool {
	for _, s := range issues {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

func TestPlanSkipsZeroWidthChannels(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	l, err := g.Plan([]impl.Material{{Name: "depthOnly", AlbedoBits: 32}})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if l.TotalBits != 48 {
		t.Fatalf("total bits: want 48, got %d", l.TotalBits)
	}
	if l.Targets != 1 {
		t.Fatalf("targets: want 1, got %d", l.Targets)
	}
	if len(l.Channels) != 2 {
		t.Fatalf("channels: want 2, got %d", len(l.Channels))
	}
	if l.Channels[0].Name != "albedo" || l.Channels[1].Name != "flags" {
		t.Fatalf("unexpected channel names: %+v", l.Channels)
	}
}

func TestPlanBuildsChannelsAndTargets(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	l, err := g.Plan([]impl.Material{standardMaterial()})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if l.TotalBits != 120 {
		t.Fatalf("total bits: want 120, got %d", l.TotalBits)
	}
	if l.Targets != 2 {
		t.Fatalf("targets: want 2, got %d", l.Targets)
	}
	if len(l.Channels) != 6 {
		t.Fatalf("channels: want 6, got %d", len(l.Channels))
	}
	want := []impl.Channel{
		{Name: "albedo", Target: 0, Offset: 0, Bits: 32},
		{Name: "normal", Target: 0, Offset: 32, Bits: 32},
		{Name: "roughness", Target: 1, Offset: 0, Bits: 8},
		{Name: "metallic", Target: 1, Offset: 8, Bits: 8},
		{Name: "emissive", Target: 1, Offset: 16, Bits: 24},
		{Name: "flags", Target: 1, Offset: 40, Bits: 16},
	}
	for i := range want {
		if l.Channels[i] != want[i] {
			t.Fatalf("channel %d: want %+v, got %+v", i, want[i], l.Channels[i])
		}
	}
}

func TestPlanRejectsEmptyMaterials(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	l, err := g.Plan(nil)
	if !errors.Is(err, impl.ErrNoMaterials) {
		t.Fatalf("want ErrNoMaterials, got %v", err)
	}
	if l.TotalBits != 0 || l.Targets != 0 || len(l.Channels) != 0 {
		t.Fatalf("failed plan must return empty layout, got %+v", l)
	}
}

func TestPlanRejectsDuplicateMaterial(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	m := standardMaterial()
	if _, err := g.Plan([]impl.Material{m, m}); !errors.Is(err, impl.ErrDuplicateMaterial) {
		t.Fatalf("want ErrDuplicateMaterial, got %v", err)
	}
}

func TestPlanAcceptsBudgetBoundary(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	m := standardMaterial()
	m.EmissiveBits = 32
	l, err := g.Plan([]impl.Material{m})
	if err != nil {
		t.Fatalf("plan at 128 bits: %v", err)
	}
	if l.TotalBits != impl.MaxGBufferBits {
		t.Fatalf("total bits: want %d, got %d", impl.MaxGBufferBits, l.TotalBits)
	}
	if l.Targets != 2 {
		t.Fatalf("targets: want 2, got %d", l.Targets)
	}
}

func TestPlanRejectsInvalidChannelWidth(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	m := standardMaterial()
	m.AlbedoBits = 24
	if _, err := g.Plan([]impl.Material{m}); !errors.Is(err, impl.ErrInvalidChannelBits) {
		t.Fatalf("want ErrInvalidChannelBits, got %v", err)
	}
}

func TestPublishIncrementsVersionAndCopies(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	l, err := g.Plan([]impl.Material{standardMaterial()})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := g.Publish(l); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if got := g.Version(); got != 1 {
		t.Fatalf("version after first publish: want 1, got %d", got)
	}
	cur := g.Current()
	if cur.Version != 1 || cur.TotalBits != 120 || cur.Targets != 2 {
		t.Fatalf("published layout mismatch: %+v", cur)
	}
	if got := g.WriteMask(0); got != 3 {
		t.Fatalf("write mask target 0: want 3, got %d", got)
	}
	if got := g.WriteMask(1); got != 60 {
		t.Fatalf("write mask target 1: want 60, got %d", got)
	}
	if got := g.WriteMask(2); got != 0 {
		t.Fatalf("write mask target 2: want 0, got %d", got)
	}
	if got := g.BytesPerPixel(); got != 15 {
		t.Fatalf("bytes per pixel: want 15, got %d", got)
	}
	l.Channels[0].Bits = 1
	cur = g.Current()
	if cur.Channels[0].Bits != 32 {
		t.Fatalf("published layout must not alias caller slice, got %+v", cur.Channels[0])
	}
	cur.Channels[0].Bits = 2
	if got := g.Current().Channels[0].Bits; got != 32 {
		t.Fatalf("Current must return a copy, got %d", got)
	}
}

func TestPublishRejectsInvalidLayout(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	bad := impl.Layout{
		Targets:   1,
		TotalBits: 200,
		Channels:  []impl.Channel{{Name: "albedo", Target: 0, Offset: 0, Bits: 32}},
	}
	if err := g.Publish(bad); !errors.Is(err, impl.ErrLayoutInvalid) {
		t.Fatalf("want ErrLayoutInvalid, got %v", err)
	}
	if got := g.Version(); got != 0 {
		t.Fatalf("version must not advance on rejected layout, got %d", got)
	}
}

func TestPackNormalRoundTripAxes(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	axes := []impl.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}}
	for _, n := range axes {
		got := g.UnpackNormal(g.PackNormal(n))
		if a := angleBetween(n, got); a > 0.5*math.Pi/180 {
			t.Fatalf("axis %+v roundtrip angle %v rad exceeds 0.5 degree", n, a)
		}
	}
}

func TestPackNormalRoundTripDiagonal(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	n := impl.Vec3{X: 0.6, Y: 0.8, Z: 0}
	got := g.UnpackNormal(g.PackNormal(n))
	if a := angleBetween(n, got); a > 0.5*math.Pi/180 {
		t.Fatalf("diagonal roundtrip angle %v rad exceeds 0.5 degree", a)
	}
}

func TestPackNormalNormalizesInput(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	got := g.UnpackNormal(g.PackNormal(impl.Vec3{Z: 5}))
	if a := angleBetween(impl.Vec3{Z: 1}, got); a > 0.5*math.Pi/180 {
		t.Fatalf("non unit input must normalize, angle %v rad", a)
	}
}

func TestEncodeAlbedoLinearPacksBytes(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	got := g.EncodeAlbedo(impl.Color{R: 0.5, G: 0.25, B: 0}, false)
	if got != 0x804000FF {
		t.Fatalf("linear albedo: want 0x804000FF, got %#x", got)
	}
	c := g.DecodeAlbedo(got, false)
	if math.Abs(c.R-0.5) > 1.0/255 || math.Abs(c.G-0.25) > 1.0/255 || c.B != 0 {
		t.Fatalf("linear decode mismatch: %+v", c)
	}
	if got := g.EncodeAlbedo(impl.Color{R: 1, G: 1, B: 1}, false); got != 0xFFFFFFFF {
		t.Fatalf("white albedo: want 0xFFFFFFFF, got %#x", got)
	}
}

func TestEncodeAlbedoSRGBTransfer(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	got := g.EncodeAlbedo(impl.Color{R: 0.5, G: 0.25, B: 0}, true)
	if got != 0xBC8900FF {
		t.Fatalf("sRGB albedo: want 0xBC8900FF, got %#x", got)
	}
	c := g.DecodeAlbedo(got, true)
	if math.Abs(c.R-0.5) > 0.01 || math.Abs(c.G-0.25) > 0.01 {
		t.Fatalf("sRGB decode mismatch: %+v", c)
	}
}

func TestValidateReportsStructuralProblems(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	dup := impl.Layout{
		Targets:   1,
		TotalBits: 64,
		Channels: []impl.Channel{
			{Name: "albedo", Target: 0, Offset: 0, Bits: 32},
			{Name: "albedo", Target: 0, Offset: 32, Bits: 32},
		},
	}
	if issues := g.Validate(dup); !containsIssue(issues, "duplicate") {
		t.Fatalf("duplicate channels not reported: %v", issues)
	}
	overflow := impl.Layout{
		Targets:   1,
		TotalBits: 32,
		Channels:  []impl.Channel{{Name: "normal", Target: 0, Offset: 48, Bits: 32}},
	}
	if issues := g.Validate(overflow); !containsIssue(issues, "overflow") {
		t.Fatalf("target overflow not reported: %v", issues)
	}
}

func TestConcurrentPublishAndCurrent(t *testing.T) {
	g := impl.NewGBufferTarget(impl.GBufferConfig{})
	l, err := g.Plan([]impl.Material{standardMaterial()})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = g.Publish(l)
			_ = g.Current()
		}()
	}
	wg.Wait()
	if got := g.Version(); got != 8 {
		t.Fatalf("version after 8 publishes: want 8, got %d", got)
	}
	cur := g.Current()
	if cur.Version != 8 || cur.TotalBits != 120 {
		t.Fatalf("final layout inconsistent: %+v", cur)
	}
}
