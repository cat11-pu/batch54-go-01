package task

import (
	"errors"
	"sync"
)

// Texture block geometry and quality floor used by the encoder.
const (
	BlockEdge      = 4
	MinPeakPSNR    = 30.0
	MaxQualityPSNR = 100.0
)

// Format enumerates the block compression formats.
type Format int

const (
	FormatAuto Format = iota
	FormatBC1
	FormatBC3
	FormatBC4
	FormatBC5
	FormatBC7
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrChannelMask      = errors.New("invalid channel mask")
	ErrUnknownFormat    = errors.New("unknown block format")
	ErrChannelMismatch  = errors.New("channels not supported by block format")
	ErrAlphaUnsupported = errors.New("alpha not supported by block format")
	ErrBudgetRange      = errors.New("psnr budget out of range")
)

// ChannelMask selects which texture channels carry data.
type ChannelMask uint8

const (
	ChannelR ChannelMask = 1 << iota
	ChannelG
	ChannelB
	ChannelA
)

const (
	ChannelRGB  = ChannelR | ChannelG | ChannelB
	ChannelRGBA = ChannelR | ChannelG | ChannelB | ChannelA
)

// Color is one uncompressed texel.
type Color struct {
	R uint8
	G uint8
	B uint8
	A uint8
}

// BlockFormat describes the chosen block format and its payload size.
type BlockFormat struct {
	Kind       Format
	BlockBytes int
	Alpha      bool
}

// Name returns the short format name.
func (f BlockFormat) Name() string { return "" }

// HasAlpha reports whether the format stores an alpha channel.
func (f BlockFormat) HasAlpha() bool { return false }

// Bytes returns the payload size of one block.
func (f BlockFormat) Bytes() int { return 0 }

// Texture is one texture to validate before encoding.
type Texture struct {
	W        int
	H        int
	Format   Format
	Channels ChannelMask
	Data     []byte
}

// EncodeStats reports cumulative encoder counters.
type EncodeStats struct {
	Blocks     int
	Downgrades int
	Rejected   int
}

// EncoderConfig tunes the quality driven downgrade behaviour.
type EncoderConfig struct {
	Quality float64
	MinPSNR float64
}

// Encoder selects block formats and encodes 4x4 blocks.
type Encoder struct {
	cfg        EncoderConfig
	mu         sync.Mutex
	blocks     int
	downgrades int
	rejected   int
}

// NewEncoder builds an encoder with the supplied quality settings.
func NewEncoder(cfg EncoderConfig) *Encoder {
	return &Encoder{cfg: cfg}
}

// Choose picks a block format for the hint and channel mask.
func (e *Encoder) Choose(hint Format, channels ChannelMask) (BlockFormat, error) {
	return BlockFormat{}, errNotImplemented
}

// Blocks returns the block grid covering a texture.
func (e *Encoder) Blocks(w, h int) (bx, by int) { return 0, 0 }

// EncodeBlock encodes one 4x4 block and reports the reconstruction PSNR.
func (e *Encoder) EncodeBlock(blocks [16]Color, f BlockFormat) ([]byte, float64) {
	return nil, 0
}

// ErrorBudget sets the minimum acceptable peak PSNR.
func (e *Encoder) ErrorBudget(minPSNR float64) error { return errNotImplemented }

// MipTailBytes returns the payload size of the mip tail for one block size.
func (e *Encoder) MipTailBytes(bpb int) int { return 0 }

// Validate reports texture level problems as human readable issues.
func (e *Encoder) Validate(tex Texture) []string { return nil }

// Stats returns cumulative counters.
func (e *Encoder) Stats() EncodeStats { return EncodeStats{} }

// ResetStats clears the cumulative counters.
func (e *Encoder) ResetStats() {}

// Supported returns the formats this encoder can produce.
func (e *Encoder) Supported() []BlockFormat { return nil }
