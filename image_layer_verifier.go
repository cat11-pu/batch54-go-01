package task

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"sync"
)

var (
	ErrInvalidDigest     = errors.New("invalid digest")
	ErrUnknownMediaType  = errors.New("unknown media type")
	ErrTooManyLayers     = errors.New("layer count exceeds limit")
	ErrDigestMismatch    = errors.New("layer digest mismatch")
	ErrSizeMismatch      = errors.New("layer size mismatch")
	ErrDiffIDMismatch    = errors.New("layer diff id mismatch")
	ErrConfigMismatch    = errors.New("config digest mismatch")
	ErrInvalidLimit      = errors.New("invalid layer limit")
	ErrDuplicateConflict = errors.New("duplicate layer digest with conflicting size")
)

// DefaultMaxLayers is the default layer count limit.
const DefaultMaxLayers = 128

// Media types understood by ClassifyLayer.
const (
	MediaTypeLayerTar  = "application/vnd.oci.image.layer.v1.tar"
	MediaTypeLayerGzip = "application/vnd.oci.image.layer.v1.tar+gzip"
	MediaTypeLayerZstd = "application/vnd.oci.image.layer.v1.tar+zstd"
)

// Digest is a content digest in the sha256:<hex> form.
type Digest string

// Compression classifies a layer media type.
type Compression int

const (
	CompressionNone Compression = iota
	CompressionGzip
	CompressionZstd
)

// Descriptor is one OCI content descriptor.
type Descriptor struct {
	MediaType string
	Digest    Digest
	Size      int64
	DiffID    Digest
}

// Manifest is an OCI image manifest.
type Manifest struct {
	Config Descriptor
	Layers []Descriptor
}

// LayerSource provides blob contents by digest.
type LayerSource interface {
	Open(d Digest) ([]byte, error)
}

// Report summarises one successful manifest verification.
type Report struct {
	Layers    int
	Deduped   int
	Opened    int
	TotalSize int64
}

// LayerDigest verifies OCI manifest layer descriptors.
type LayerDigest struct {
	mu    sync.RWMutex
	limit int
}

// NewLayerDigest returns a verifier with the default layer limit.
func NewLayerDigest() *LayerDigest {
	return &LayerDigest{limit: DefaultMaxLayers}
}

// MaxLayers installs a new positive layer count limit.
func (v *LayerDigest) MaxLayers(n int) error {
	if n <= 0 {
		return ErrInvalidLimit
	}
	v.mu.Lock()
	v.limit = n
	v.mu.Unlock()
	return nil
}

// Limit returns the current layer count limit.
func (v *LayerDigest) Limit() int {
	v.mu.RLock()
	limit := v.limit
	v.mu.RUnlock()
	if limit <= 0 {
		return DefaultMaxLayers
	}
	return limit
}

// VerifyManifest verifies config and layer blobs against the manifest.
func (v *LayerDigest) VerifyManifest(m Manifest, src LayerSource) (Report, error) {
	if err := v.VerifyChain(m); err != nil {
		return Report{}, err
	}

	layers, removed := v.Dedup(m.Layers)
	classes := make([]Compression, len(layers))
	for i := range layers {
		class, err := v.ClassifyLayer(layers[i].MediaType)
		if err != nil {
			return Report{}, err
		}
		classes[i] = class
	}
	if src == nil {
		return Report{}, errors.New("nil layer source")
	}

	configDigest, err := v.ConfigDigest(m)
	if err != nil {
		return Report{}, err
	}
	configBlob, err := src.Open(configDigest)
	if err != nil {
		return Report{}, err
	}
	if digestOf(configBlob) != configDigest {
		return Report{}, ErrConfigMismatch
	}

	report := Report{
		Deduped:   removed,
		Opened:    1,
		TotalSize: m.Config.Size,
	}
	for i, layer := range layers {
		expected, err := v.ExpectedDigest(layer)
		if err != nil {
			return Report{}, err
		}
		blob, err := src.Open(expected)
		if err != nil {
			return Report{}, err
		}
		if int64(len(blob)) != layer.Size {
			return Report{}, ErrSizeMismatch
		}
		if digestOf(blob) != expected {
			return Report{}, ErrDigestMismatch
		}
		if classes[i] == CompressionGzip {
			if err := verifyGzipDiffID(blob, layer.DiffID); err != nil {
				return Report{}, err
			}
		}

		report.Layers++
		report.Opened++
		report.TotalSize += layer.Size
	}

	return report, nil
}

// VerifyChain checks the manifest structure without opening any blob.
func (v *LayerDigest) VerifyChain(m Manifest) error {
	if len(m.Layers) > v.Limit() {
		return ErrTooManyLayers
	}
	if _, err := v.ConfigDigest(m); err != nil {
		return err
	}

	seen := make(map[Digest]int64, len(m.Layers))
	for i := range m.Layers {
		digest, err := v.ExpectedDigest(m.Layers[i])
		if err != nil {
			return err
		}
		if size, ok := seen[digest]; ok && size != m.Layers[i].Size {
			return ErrDuplicateConflict
		}
		seen[digest] = m.Layers[i].Size
	}
	return nil
}

// ConfigDigest returns the validated config digest of the manifest.
func (v *LayerDigest) ConfigDigest(m Manifest) (Digest, error) {
	return v.ExpectedDigest(m.Config)
}

// ExpectedDigest returns the normalised digest of the descriptor.
func (v *LayerDigest) ExpectedDigest(d Descriptor) (Digest, error) {
	digest := strings.ToLower(strings.TrimSpace(string(d.Digest)))
	const prefix = "sha256:"
	if len(digest) != len(prefix)+sha256.Size*2 || !strings.HasPrefix(digest, prefix) {
		return "", ErrInvalidDigest
	}
	hexPart := digest[len(prefix):]
	for i := 0; i < len(hexPart); i++ {
		c := hexPart[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", ErrInvalidDigest
		}
	}
	return Digest(digest), nil
}

// ClassifyLayer maps a layer media type to its compression.
func (v *LayerDigest) ClassifyLayer(mediaType string) (Compression, error) {
	switch mediaType {
	case MediaTypeLayerTar:
		return CompressionNone, nil
	case MediaTypeLayerGzip:
		return CompressionGzip, nil
	case MediaTypeLayerZstd:
		return CompressionZstd, nil
	default:
		return CompressionNone, ErrUnknownMediaType
	}
}

// Dedup removes repeated digests keeping the first occurrence.
func (v *LayerDigest) Dedup(layers []Descriptor) ([]Descriptor, int) {
	unique := make([]Descriptor, 0, len(layers))
	seen := make(map[Digest]struct{}, len(layers))
	removed := 0
	for i := range layers {
		key, err := v.ExpectedDigest(layers[i])
		if err != nil {
			key = Digest(strings.ToLower(strings.TrimSpace(string(layers[i].Digest))))
		}
		if _, ok := seen[key]; ok {
			removed++
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, layers[i])
	}
	return unique, removed
}

func digestOf(blob []byte) Digest {
	sum := sha256.Sum256(blob)
	return Digest("sha256:" + hex.EncodeToString(sum[:]))
}

func verifyGzipDiffID(blob []byte, expected Digest) error {
	want, err := (&LayerDigest{}).ExpectedDigest(Descriptor{Digest: expected})
	if err != nil {
		return ErrDiffIDMismatch
	}

	zr, err := gzip.NewReader(bytes.NewReader(blob))
	if err != nil {
		return errors.Join(ErrDiffIDMismatch, err)
	}
	hasher := sha256.New()
	_, copyErr := io.Copy(hasher, zr)
	closeErr := zr.Close()
	if copyErr != nil {
		return errors.Join(ErrDiffIDMismatch, copyErr)
	}
	if closeErr != nil {
		return errors.Join(ErrDiffIDMismatch, closeErr)
	}

	got := Digest("sha256:" + hex.EncodeToString(hasher.Sum(nil)))
	if got != want {
		return ErrDiffIDMismatch
	}
	return nil
}

// String returns the digest text.
func (d Digest) String() string { return string(d) }

// String names the compression.
func (c Compression) String() string {
	switch c {
	case CompressionNone:
		return "none"
	case CompressionGzip:
		return "gzip"
	case CompressionZstd:
		return "zstd"
	default:
		return "unknown"
	}
}
