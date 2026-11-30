package task

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
)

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
	ErrNoMaterials        = errors.New("no materials")
	ErrDuplicateMaterial  = errors.New("duplicate material")
	ErrInvalidChannelBits = errors.New("invalid channel bit width")
	ErrBudgetExceeded     = errors.New("g-buffer bit budget exceeded")
	ErrTargetLimit        = errors.New("target count exceeded")
	ErrLayoutInvalid      = errors.New("layout invalid")
)

var channelOrder = [...]string{
	"albedo",
	"normal",
	"roughness",
	"metallic",
	"emissive",
	"flags",
}

var channelMask = map[string]uint8{
	"albedo":    1,
	"normal":    2,
	"roughness": 4,
	"metallic":  8,
	"emissive":  16,
	"flags":     32,
}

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
	cfg       GBufferConfig
	published atomic.Pointer[Layout]
}

// NewGBufferTarget builds a planner with defaults for unset fields.
func NewGBufferTarget(cfg GBufferConfig) *GBufferTarget {
	if cfg.MaxBits <= 0 || cfg.MaxBits > MaxGBufferBits {
		cfg.MaxBits = MaxGBufferBits
	}
	if cfg.Targets <= 0 {
		cfg.Targets = DefaultTargets
	}
	return &GBufferTarget{cfg: cfg}
}

// Plan packs the union of the material channels into render targets.
func (g *GBufferTarget) Plan(mats []Material) (Layout, error) {
	if len(mats) == 0 {
		return Layout{}, ErrNoMaterials
	}

	seenNames := make(map[string]struct{}, len(mats))
	widths := make(map[string]int, len(channelOrder))
	hasSRGB := false

	for _, mat := range mats {
		if _, exists := seenNames[mat.Name]; exists {
			return Layout{}, ErrDuplicateMaterial
		}
		seenNames[mat.Name] = struct{}{}

		if !validMaterialBits(mat) {
			return Layout{}, ErrInvalidChannelBits
		}

		mergeMaterialWidths(widths, mat)
		hasSRGB = hasSRGB || (mat.SRGB && mat.AlbedoBits != 0)
	}

	// Flags are part of every layout, even when no material declares them.
	widths["flags"] = LayoutFlagsBits

	totalBits := 0
	for _, name := range channelOrder {
		totalBits += widths[name]
	}
	if totalBits > g.cfg.MaxBits {
		return Layout{}, ErrBudgetExceeded
	}

	channels := make([]Channel, 0, len(channelOrder))
	target := 0
	offset := 0
	for _, name := range channelOrder {
		bits := widths[name]
		if bits == 0 {
			continue
		}
		if offset+bits > TargetBits {
			target++
			offset = 0
		}
		if target >= g.cfg.Targets {
			return Layout{}, ErrTargetLimit
		}
		channels = append(channels, Channel{
			Name:   name,
			Target: target,
			Offset: offset,
			Bits:   bits,
			SRGB:   name == "albedo" && hasSRGB,
		})
		offset += bits
	}

	return Layout{
		Targets:   target + 1,
		Channels:  channels,
		TotalBits: totalBits,
		Linear:    g.cfg.Linear,
	}, nil
}

// Publish validates and atomically installs layout as the current layout.
func (g *GBufferTarget) Publish(layout Layout) error {
	candidate := cloneLayout(layout)
	if issues := g.Validate(candidate); len(issues) != 0 {
		return ErrLayoutInvalid
	}

	for {
		current := g.published.Load()
		next := cloneLayout(candidate)
		if current == nil {
			next.Version = 1
		} else {
			next.Version = current.Version + 1
		}
		if g.published.CompareAndSwap(current, &next) {
			return nil
		}
	}
}

// Current returns a deep copy of the published layout.
func (g *GBufferTarget) Current() Layout {
	current := g.published.Load()
	if current == nil {
		return Layout{}
	}
	return cloneLayout(*current)
}

// Version returns the published layout version, starting at zero.
func (g *GBufferTarget) Version() uint64 {
	current := g.published.Load()
	if current == nil {
		return 0
	}
	return current.Version
}

// PackNormal encodes n as two 16 bit octahedral coordinates.
func (g *GBufferTarget) PackNormal(n Vec3) uint32 {
	n = normalize(n)

	sum := math.Abs(n.X) + math.Abs(n.Y) + math.Abs(n.Z)
	x := n.X / sum
	y := n.Y / sum
	if n.Z < 0 {
		x, y = (1-math.Abs(y))*signNotZero(x), (1-math.Abs(x))*signNotZero(y)
	}

	u := quantizeOctahedral(x)
	v := quantizeOctahedral(y)
	return u | v<<16
}

// UnpackNormal decodes two 16 bit octahedral coordinates into a unit normal.
func (g *GBufferTarget) UnpackNormal(v uint32) Vec3 {
	x := float64(v&0xffff)/65535*2 - 1
	y := float64(uint16(v>>16))/65535*2 - 1
	z := 1 - math.Abs(x) - math.Abs(y)
	if z < 0 {
		x, y = (1-math.Abs(y))*signNotZero(x), (1-math.Abs(x))*signNotZero(y)
	}
	return normalize(Vec3{X: x, Y: y, Z: z})
}

// EncodeAlbedo packs c into 8:8:8:8, optionally applying the sRGB transfer.
func (g *GBufferTarget) EncodeAlbedo(c Color, srgb bool) uint32 {
	r := clamp01(c.R)
	gr := clamp01(c.G)
	b := clamp01(c.B)
	if srgb {
		r = linearToSRGB(r)
		gr = linearToSRGB(gr)
		b = linearToSRGB(b)
	}

	return uint32(quantizeByte(r))<<24 |
		uint32(quantizeByte(gr))<<16 |
		uint32(quantizeByte(b))<<8 |
		0xff
}

// DecodeAlbedo unpacks a packed albedo value back into linear color.
func (g *GBufferTarget) DecodeAlbedo(v uint32, srgb bool) Color {
	r := float64(uint8(v>>24)) / 255
	gr := float64(uint8(v>>16)) / 255
	b := float64(uint8(v>>8)) / 255
	if srgb {
		r = srgbToLinear(r)
		gr = srgbToLinear(gr)
		b = srgbToLinear(b)
	}
	return Color{R: r, G: gr, B: b, A: 1}
}

// WriteMask returns the channel mask of the published layout for target.
func (g *GBufferTarget) WriteMask(target int) uint8 {
	current := g.published.Load()
	if current == nil || target < 0 || target >= current.Targets {
		return 0
	}

	var mask uint8
	for _, channel := range current.Channels {
		if channel.Target == target {
			mask |= channelMask[channel.Name]
		}
	}
	return mask
}

// BytesPerPixel returns the packed size of the published layout.
func (g *GBufferTarget) BytesPerPixel() int {
	current := g.published.Load()
	if current == nil {
		return 0
	}
	return (current.TotalBits + 7) / 8
}

// Validate reports layout problems as human readable strings.
func (g *GBufferTarget) Validate(layout Layout) []string {
	var issues []string

	if layout.Targets <= 0 {
		issues = append(issues, "invalid target count")
	}
	if layout.Targets > g.cfg.Targets {
		issues = append(issues, fmt.Sprintf("target count %d exceeds limit %d", layout.Targets, g.cfg.Targets))
	}
	if layout.TotalBits < 0 || layout.TotalBits > g.cfg.MaxBits {
		issues = append(issues, fmt.Sprintf("total bits %d exceeds budget %d", layout.TotalBits, g.cfg.MaxBits))
	}

	used := g.BitsUsed(layout)
	if used != layout.TotalBits {
		issues = append(issues, fmt.Sprintf("total bits mismatch: declared %d, used %d", layout.TotalBits, used))
	}
	if used > g.cfg.MaxBits {
		issues = append(issues, fmt.Sprintf("channel bits %d exceed budget %d", used, g.cfg.MaxBits))
	}

	seenNames := make(map[string]struct{}, len(layout.Channels))
	flagsSeen := false
	for _, channel := range layout.Channels {
		if _, known := channelMask[channel.Name]; !known {
			issues = append(issues, fmt.Sprintf("unknown channel %q", channel.Name))
		}
		if _, exists := seenNames[channel.Name]; exists {
			issues = append(issues, fmt.Sprintf("duplicate channel %q", channel.Name))
		}
		seenNames[channel.Name] = struct{}{}
		if channel.Name == "flags" {
			flagsSeen = true
		}

		if !validChannelWidth(channel.Name, channel.Bits) {
			issues = append(issues, fmt.Sprintf("invalid channel bits: %q has %d bits", channel.Name, channel.Bits))
		}
		if channel.Target < 0 || channel.Target >= layout.Targets {
			issues = append(issues, fmt.Sprintf("invalid target %d for channel %q", channel.Target, channel.Name))
		}
		if channel.Offset < 0 || channel.Bits < 0 || channel.Offset+channel.Bits > TargetBits {
			issues = append(issues, fmt.Sprintf("channel %q overflow: offset %d + bits %d exceeds target width %d", channel.Name, channel.Offset, channel.Bits, TargetBits))
		}
		if channel.SRGB && channel.Name != "albedo" {
			issues = append(issues, fmt.Sprintf("color space flag is invalid for channel %q", channel.Name))
		}
		if layout.Linear && channel.SRGB {
			issues = append(issues, fmt.Sprintf("color space mismatch: channel %q is sRGB but layout is linear", channel.Name))
		}
	}

	if !flagsSeen {
		issues = append(issues, "missing flags channel")
	}

	for i := 0; i < len(layout.Channels); i++ {
		a := layout.Channels[i]
		for j := i + 1; j < len(layout.Channels); j++ {
			b := layout.Channels[j]
			if a.Target != b.Target || a.Bits <= 0 || b.Bits <= 0 {
				continue
			}
			if a.Offset < b.Offset+b.Bits && b.Offset < a.Offset+a.Bits {
				issues = append(issues, fmt.Sprintf("channels %q and %q overlap on target %d", a.Name, b.Name, a.Target))
			}
		}
	}

	return issues
}

// BitsUsed returns the sum of all channel widths of layout.
func (g *GBufferTarget) BitsUsed(layout Layout) int {
	total := 0
	for _, channel := range layout.Channels {
		total += channel.Bits
	}
	return total
}

func validMaterialBits(mat Material) bool {
	if (mat.AlbedoBits != 0 && mat.AlbedoBits != 32) ||
		(mat.NormalBits != 0 && mat.NormalBits != NormalChannelBits) ||
		(mat.RoughBits != 0 && mat.RoughBits != 8) ||
		(mat.MetalBits != 0 && mat.MetalBits != 8) {
		return false
	}
	if mat.EmissiveBits < 0 || mat.EmissiveBits > TargetBits || mat.EmissiveBits%8 != 0 {
		return false
	}
	return true
}

func validChannelWidth(name string, bits int) bool {
	switch name {
	case "albedo":
		return bits == 32
	case "normal":
		return bits == NormalChannelBits
	case "roughness", "metallic":
		return bits == 8
	case "emissive":
		return bits > 0 && bits <= TargetBits && bits%8 == 0
	case "flags":
		return bits == LayoutFlagsBits
	default:
		return false
	}
}

func mergeMaterialWidths(widths map[string]int, mat Material) {
	mergeWidth(widths, "albedo", mat.AlbedoBits)
	mergeWidth(widths, "normal", mat.NormalBits)
	mergeWidth(widths, "roughness", mat.RoughBits)
	mergeWidth(widths, "metallic", mat.MetalBits)
	mergeWidth(widths, "emissive", mat.EmissiveBits)
}

func mergeWidth(widths map[string]int, name string, bits int) {
	if bits > widths[name] {
		widths[name] = bits
	}
}

func cloneLayout(layout Layout) Layout {
	clone := layout
	if layout.Channels != nil {
		clone.Channels = append([]Channel(nil), layout.Channels...)
	}
	return clone
}

func normalize(v Vec3) Vec3 {
	x, y, z := v.X, v.Y, v.Z
	if math.IsNaN(x) || math.IsNaN(y) || math.IsNaN(z) ||
		math.IsInf(x, 0) || math.IsInf(y, 0) || math.IsInf(z, 0) {
		return Vec3{Z: 1}
	}

	scale := math.Max(math.Abs(x), math.Max(math.Abs(y), math.Abs(z)))
	if scale == 0 {
		return Vec3{Z: 1}
	}
	x /= scale
	y /= scale
	z /= scale

	length := math.Sqrt(x*x + y*y + z*z)
	if length == 0 {
		return Vec3{Z: 1}
	}
	return Vec3{X: x / length, Y: y / length, Z: z / length}
}

func signNotZero(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func quantizeOctahedral(v float64) uint32 {
	q := math.Round((v + 1) * 0.5 * 65535)
	if q <= 0 {
		return 0
	}
	if q >= 65535 {
		return 65535
	}
	return uint32(q)
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func quantizeByte(v float64) uint8 {
	return uint8(math.Round(clamp01(v) * 255))
}

func linearToSRGB(v float64) float64 {
	v = clamp01(v)
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

func srgbToLinear(v float64) float64 {
	v = clamp01(v)
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}
