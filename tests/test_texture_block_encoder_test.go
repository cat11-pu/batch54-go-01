package task

import (
	"errors"
	"strings"
	"testing"

	impl "gsb/batch54-go-game-b-14"
)

func uniformBlock(c impl.Color) [16]impl.Color {
	var block [16]impl.Color
	for i := range block {
		block[i] = c
	}
	return block
}

func TestChooseAutoRGBPicksBC1(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{Quality: 0.5})
	bf, err := enc.Choose(impl.FormatAuto, impl.ChannelRGB)
	if err != nil {
		t.Fatalf("Choose(auto, rgb): %v", err)
	}
	if bf.Kind != impl.FormatBC1 {
		t.Fatalf("Kind = %v, want BC1", bf.Kind)
	}
	if bf.BlockBytes != 8 {
		t.Fatalf("BlockBytes = %d, want 8", bf.BlockBytes)
	}
	if bf.HasAlpha() {
		t.Fatalf("BC1 reported alpha support")
	}
	if bf.Bytes() != 8 {
		t.Fatalf("Bytes() = %d, want 8", bf.Bytes())
	}
	if bf.Name() != "BC1" {
		t.Fatalf("Name() = %q, want BC1", bf.Name())
	}
}

func TestChooseAutoRGBAPicksBC3(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{Quality: 0.9})
	bf, err := enc.Choose(impl.FormatAuto, impl.ChannelRGBA)
	if err != nil {
		t.Fatalf("Choose(auto, rgba): %v", err)
	}
	if bf.Kind != impl.FormatBC3 {
		t.Fatalf("Kind = %v, want BC3", bf.Kind)
	}
	if bf.BlockBytes != 16 {
		t.Fatalf("BlockBytes = %d, want 16", bf.BlockBytes)
	}
	if !bf.HasAlpha() {
		t.Fatalf("BC3 reported no alpha support")
	}
	if bf.Name() != "BC3" {
		t.Fatalf("Name() = %q, want BC3", bf.Name())
	}
}

func TestChooseSingleChannelPicksBC4(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{Quality: 0.5})
	bf, err := enc.Choose(impl.FormatAuto, impl.ChannelR)
	if err != nil {
		t.Fatalf("Choose(auto, r): %v", err)
	}
	if bf.Kind != impl.FormatBC4 {
		t.Fatalf("Kind = %v, want BC4", bf.Kind)
	}
	if bf.BlockBytes != 8 {
		t.Fatalf("BlockBytes = %d, want 8", bf.BlockBytes)
	}
	if bf.Name() != "BC4" {
		t.Fatalf("Name() = %q, want BC4", bf.Name())
	}
}

func TestChooseTwoChannelPicksBC5(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{Quality: 0.5})
	bf, err := enc.Choose(impl.FormatAuto, impl.ChannelR|impl.ChannelG)
	if err != nil {
		t.Fatalf("Choose(auto, rg): %v", err)
	}
	if bf.Kind != impl.FormatBC5 {
		t.Fatalf("Kind = %v, want BC5", bf.Kind)
	}
	if bf.BlockBytes != 16 {
		t.Fatalf("BlockBytes = %d, want 16", bf.BlockBytes)
	}
	if bf.HasAlpha() {
		t.Fatalf("BC5 reported alpha support")
	}
}

func TestChooseRejectsEmptyChannelMask(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	if _, err := enc.Choose(impl.FormatAuto, 0); !errors.Is(err, impl.ErrChannelMask) {
		t.Fatalf("Choose(empty): want ErrChannelMask, got %v", err)
	}
}

func TestChooseRejectsUnknownHint(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	if _, err := enc.Choose(impl.Format(99), impl.ChannelRGB); !errors.Is(err, impl.ErrUnknownFormat) {
		t.Fatalf("Choose(unknown): want ErrUnknownFormat, got %v", err)
	}
}

func TestBlocksRoundsForMultipleSizes(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	bx, by := enc.Blocks(16, 8)
	if bx != 4 || by != 2 {
		t.Fatalf("Blocks(16,8) = (%d,%d), want (4,2)", bx, by)
	}
	bx, by = enc.Blocks(64, 32)
	if bx != 16 || by != 8 {
		t.Fatalf("Blocks(64,32) = (%d,%d), want (16,8)", bx, by)
	}
}

func TestEncodeBlockBC1LengthAndPSNR(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	bf := impl.BlockFormat{Kind: impl.FormatBC1, BlockBytes: 8}
	data, psnr := enc.EncodeBlock(uniformBlock(impl.Color{R: 255, G: 255, B: 255, A: 255}), bf)
	if len(data) != 8 {
		t.Fatalf("BC1 payload length = %d, want 8", len(data))
	}
	if psnr < impl.MinPeakPSNR {
		t.Fatalf("BC1 peak PSNR = %v, want at least %v", psnr, impl.MinPeakPSNR)
	}
}

func TestEncodeBlockBC4Length(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	bf := impl.BlockFormat{Kind: impl.FormatBC4, BlockBytes: 8}
	data, psnr := enc.EncodeBlock(uniformBlock(impl.Color{R: 128, G: 128, B: 128, A: 255}), bf)
	if len(data) != 8 {
		t.Fatalf("BC4 payload length = %d, want 8", len(data))
	}
	if psnr < impl.MinPeakPSNR {
		t.Fatalf("BC4 peak PSNR = %v, want at least %v", psnr, impl.MinPeakPSNR)
	}
}

func TestEncodeBlockBC7Length(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	bf := impl.BlockFormat{Kind: impl.FormatBC7, BlockBytes: 16, Alpha: true}
	data, psnr := enc.EncodeBlock(uniformBlock(impl.Color{R: 32, G: 64, B: 96, A: 200}), bf)
	if len(data) != 16 {
		t.Fatalf("BC7 payload length = %d, want 16", len(data))
	}
	if psnr < impl.MinPeakPSNR {
		t.Fatalf("BC7 peak PSNR = %v, want at least %v", psnr, impl.MinPeakPSNR)
	}
}

func TestErrorBudgetRange(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	if err := enc.ErrorBudget(0); !errors.Is(err, impl.ErrBudgetRange) {
		t.Fatalf("ErrorBudget(0): want ErrBudgetRange, got %v", err)
	}
	if err := enc.ErrorBudget(101); !errors.Is(err, impl.ErrBudgetRange) {
		t.Fatalf("ErrorBudget(101): want ErrBudgetRange, got %v", err)
	}
	if err := enc.ErrorBudget(35); err != nil {
		t.Fatalf("ErrorBudget(35): unexpected error %v", err)
	}
}

func TestMipTailBytes(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	if got := enc.MipTailBytes(8); got != 24 {
		t.Fatalf("MipTailBytes(8) = %d, want 24", got)
	}
	if got := enc.MipTailBytes(16); got != 48 {
		t.Fatalf("MipTailBytes(16) = %d, want 48", got)
	}
	if got := enc.MipTailBytes(12); got != -1 {
		t.Fatalf("MipTailBytes(12) = %d, want -1", got)
	}
}

func TestValidateFlagsSizeMismatch(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	issues := enc.Validate(impl.Texture{
		W:        8,
		H:        8,
		Format:   impl.FormatBC1,
		Channels: impl.ChannelRGB,
		Data:     make([]byte, 8),
	})
	if len(issues) == 0 {
		t.Fatalf("Validate returned no issues for truncated payload")
	}
	if joined := strings.Join(issues, "; "); !strings.Contains(joined, "size") {
		t.Fatalf("issues = %q, want a size mismatch entry", joined)
	}
}

func TestStatsCountEncodedAndReset(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	bf := impl.BlockFormat{Kind: impl.FormatBC1, BlockBytes: 8}
	block := uniformBlock(impl.Color{R: 10, G: 20, B: 30, A: 255})
	for i := 0; i < 2; i++ {
		data, _ := enc.EncodeBlock(block, bf)
		if len(data) != 8 {
			t.Fatalf("encode %d payload length = %d, want 8", i, len(data))
		}
	}
	if got := enc.Stats().Blocks; got != 2 {
		t.Fatalf("Stats().Blocks = %d, want 2", got)
	}
	enc.ResetStats()
	if st := enc.Stats(); st.Blocks != 0 || st.Downgrades != 0 || st.Rejected != 0 {
		t.Fatalf("Stats after reset = %+v, want all zero", st)
	}
}

func TestSupportedFormats(t *testing.T) {
	enc := impl.NewEncoder(impl.EncoderConfig{})
	formats := enc.Supported()
	if len(formats) != 5 {
		t.Fatalf("Supported() returned %d formats, want 5", len(formats))
	}
	seen := make(map[impl.Format]bool, len(formats))
	for _, f := range formats {
		seen[f.Kind] = true
	}
	if !seen[impl.FormatBC1] || !seen[impl.FormatBC3] || !seen[impl.FormatBC4] ||
		!seen[impl.FormatBC5] || !seen[impl.FormatBC7] {
		t.Fatalf("Supported() = %+v, missing one of BC1/BC3/BC4/BC5/BC7", formats)
	}
}
