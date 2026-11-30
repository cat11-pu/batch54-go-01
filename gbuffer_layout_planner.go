package task

import "errors"

const (
	// MaxGBufferBits is the total per-pixel budget of the G-Buffer.
	MaxGBufferBits = 128
	// TargetBits is the width of one render target.
	TargetBits = 64
	// LayoutFlagsBits is the width of the shared material flag channel.
	LayoutFlagsBits = 16
	// NormalChannelBits is the octahedral normal width (2 x 16 bit).
	NormalChannelBits = 32
	// DefaultTargets is the default number of render targets.
	DefaultTargets = 4
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrNoMaterials        = errors.New("no materials")
	ErrDuplicateMaterial  = errors.New("duplicate material")
	ErrInvalidChannelBits = errors.New("invalid channel bit width")
	ErrBudgetExceeded     = errors.New("g-buffer bit budget exceeded")
	ErrTargetLimit        = errors.New("target count exceeded")
	ErrLayoutInvalid      = errors.New("layout invalid")
)

// Vec3 is a three component vector.
type Vec3 struct {
	X, Y, Z float64
}

// Color is a linear RGB color with an unused alpha hint.
type Color struct {
	R, G, B, A float64
}

// Material declares the channel widths one material needs in the G-Buffer.
type Material struct {
	Name         string
	AlbedoBits   int
	NormalBits   int
	RoughBits    int
	MetalBits    int
	EmissiveBits int
	SRGB         bool
}

// Channel is one packed G-Buffer channel.
type Channel struct {
	Name   string
	Target int
	Offset int
	Bits   int
	SRGB   bool
}

// Layout is an immutable published G-Buffer description.
type Layout struct {
	Version   uint64
	Targets   int
	Channels  []Channel
	TotalBits int
	Linear    bool
}

// GBufferConfig configures the planner.
type GBufferConfig struct {
	MaxBits int
	Targets int
	Linear  bool
}

// GBufferTarget plans and publishes deferred shading G-Buffer layouts.
type GBufferTarget struct {
	cfg GBufferConfig
}

// NewGBufferTarget builds a planner with defaults for unset fields.
func NewGBufferTarget(cfg GBufferConfig) *GBufferTarget {
	return &GBufferTarget{cfg: cfg}
}

// Plan packs the union of the material channels into render targets.
func (g *GBufferTarget) Plan(mats []Material) (Layout, error) { return Layout{}, errNotImplemented }

// Publish validates and atomically installs layout as the current layout.
func (g *GBufferTarget) Publish(layout Layout) error { return errNotImplemented }

// Current returns a deep copy of the published layout.
func (g *GBufferTarget) Current() Layout { return Layout{} }

// Version returns the published layout version, starting at zero.
func (g *GBufferTarget) Version() uint64 { return 0 }

// PackNormal encodes n as two 16 bit octahedral coordinates.
func (g *GBufferTarget) PackNormal(n Vec3) uint32 { return 0 }

// UnpackNormal decodes two 16 bit octahedral coordinates into a unit normal.
func (g *GBufferTarget) UnpackNormal(v uint32) Vec3 { return Vec3{} }

// EncodeAlbedo packs c into 8:8:8:8, optionally applying the sRGB transfer.
func (g *GBufferTarget) EncodeAlbedo(c Color, srgb bool) uint32 { return 0 }

// DecodeAlbedo unpacks a packed albedo value back into linear color.
func (g *GBufferTarget) DecodeAlbedo(v uint32, srgb bool) Color { return Color{} }

// WriteMask returns the channel mask of the published layout for target.
func (g *GBufferTarget) WriteMask(target int) uint8 { return 0 }

// BytesPerPixel returns the packed size of the published layout.
func (g *GBufferTarget) BytesPerPixel() int { return 0 }

// Validate reports layout problems as human readable strings.
func (g *GBufferTarget) Validate(layout Layout) []string { return nil }

// BitsUsed returns the sum of all channel widths of layout.
func (g *GBufferTarget) BitsUsed(layout Layout) int { return 0 }
