package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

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
func NewLayerDigest() *LayerDigest { return &LayerDigest{} }

// MaxLayers installs a new positive layer count limit.
func (v *LayerDigest) MaxLayers(n int) error { return errNotImplemented }

// Limit returns the current layer count limit.
func (v *LayerDigest) Limit() int { return 0 }

// VerifyManifest verifies config and layer blobs against the manifest.
func (v *LayerDigest) VerifyManifest(m Manifest, src LayerSource) (Report, error) {
	return Report{}, errNotImplemented
}

// VerifyChain checks the manifest structure without opening any blob.
func (v *LayerDigest) VerifyChain(m Manifest) error { return errNotImplemented }

// ConfigDigest returns the validated config digest of the manifest.
func (v *LayerDigest) ConfigDigest(m Manifest) (Digest, error) { return "", errNotImplemented }

// ExpectedDigest returns the normalised digest of the descriptor.
func (v *LayerDigest) ExpectedDigest(d Descriptor) (Digest, error) { return "", errNotImplemented }

// ClassifyLayer maps a layer media type to its compression.
func (v *LayerDigest) ClassifyLayer(mediaType string) (Compression, error) {
	return CompressionNone, errNotImplemented
}

// Dedup removes repeated digests keeping the first occurrence.
func (v *LayerDigest) Dedup(layers []Descriptor) ([]Descriptor, int) { return nil, 0 }

// String returns the digest text.
func (d Digest) String() string { return string(d) }

// String names the compression.
func (c Compression) String() string { return "" }
