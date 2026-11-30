package task

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-d-15"
)

func hexDigest(seed string) impl.Digest {
	sum := sha256.Sum256([]byte(seed))
	return impl.Digest("sha256:" + hex.EncodeToString(sum[:]))
}

func gzipBytes(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func plainLayer(blob []byte) impl.Descriptor {
	return impl.Descriptor{
		MediaType: impl.MediaTypeLayerTar,
		Digest:    hexDigest(string(blob)),
		Size:      int64(len(blob)),
	}
}

func gzipLayer(t *testing.T, raw []byte) (impl.Descriptor, []byte) {
	t.Helper()
	blob := gzipBytes(t, raw)
	return impl.Descriptor{
		MediaType: impl.MediaTypeLayerGzip,
		Digest:    hexDigest(string(blob)),
		Size:      int64(len(blob)),
		DiffID:    hexDigest(string(raw)),
	}, blob
}

func configDesc(blob []byte) impl.Descriptor {
	return impl.Descriptor{
		MediaType: "application/vnd.oci.image.config.v1+json",
		Digest:    hexDigest(string(blob)),
		Size:      int64(len(blob)),
	}
}

type fakeSource struct {
	mu    sync.Mutex
	blobs map[impl.Digest][]byte
	opens int
}

func newSource() *fakeSource {
	return &fakeSource{blobs: map[impl.Digest][]byte{}}
}

func (f *fakeSource) add(blob []byte) impl.Digest {
	d := hexDigest(string(blob))
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blobs[d] = blob
	return d
}

func (f *fakeSource) Open(d impl.Digest) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opens++
	blob, ok := f.blobs[d]
	if !ok {
		return nil, errors.New("blob missing")
	}
	return blob, nil
}

func TestDefaultLayerLimitIs128(t *testing.T) {
	v := impl.NewLayerDigest()
	if got := v.Limit(); got != impl.DefaultMaxLayers {
		t.Fatalf("Limit() = %d, want %d", got, impl.DefaultMaxLayers)
	}
}

func TestMaxLayersRejectsNonPositive(t *testing.T) {
	v := impl.NewLayerDigest()
	if err := v.MaxLayers(0); !errors.Is(err, impl.ErrInvalidLimit) {
		t.Fatalf("MaxLayers(0): want ErrInvalidLimit, got %v", err)
	}
	if err := v.MaxLayers(-3); !errors.Is(err, impl.ErrInvalidLimit) {
		t.Fatalf("MaxLayers(-3): want ErrInvalidLimit, got %v", err)
	}
	if err := v.MaxLayers(3); err != nil {
		t.Fatalf("MaxLayers(3): %v", err)
	}
	if got := v.Limit(); got != 3 {
		t.Fatalf("Limit() = %d, want 3", got)
	}
}

func TestClassifyLayerTar(t *testing.T) {
	c, err := impl.NewLayerDigest().ClassifyLayer(impl.MediaTypeLayerTar)
	if err != nil {
		t.Fatalf("ClassifyLayer: %v", err)
	}
	if c != impl.CompressionNone {
		t.Fatalf("compression = %v, want none", c)
	}
}

func TestClassifyLayerGzip(t *testing.T) {
	c, err := impl.NewLayerDigest().ClassifyLayer(impl.MediaTypeLayerGzip)
	if err != nil {
		t.Fatalf("ClassifyLayer: %v", err)
	}
	if c != impl.CompressionGzip {
		t.Fatalf("compression = %v, want gzip", c)
	}
}

func TestClassifyLayerZstd(t *testing.T) {
	c, err := impl.NewLayerDigest().ClassifyLayer(impl.MediaTypeLayerZstd)
	if err != nil {
		t.Fatalf("ClassifyLayer: %v", err)
	}
	if c != impl.CompressionZstd {
		t.Fatalf("compression = %v, want zstd", c)
	}
}

func TestClassifyLayerUnknown(t *testing.T) {
	_, err := impl.NewLayerDigest().ClassifyLayer("application/vnd.docker.image.rootfs.diff.tar")
	if !errors.Is(err, impl.ErrUnknownMediaType) {
		t.Fatalf("want ErrUnknownMediaType, got %v", err)
	}
}

func TestExpectedDigestNormalizesCase(t *testing.T) {
	hexPart := strings.Repeat("ABCDEF01", 8)
	d := impl.Descriptor{Digest: impl.Digest("SHA256:" + hexPart)}
	got, err := impl.NewLayerDigest().ExpectedDigest(d)
	if err != nil {
		t.Fatalf("ExpectedDigest: %v", err)
	}
	want := impl.Digest("sha256:" + strings.ToLower(hexPart))
	if got != want {
		t.Fatalf("digest = %q, want %q", got, want)
	}
}

func TestExpectedDigestRejectsMalformed(t *testing.T) {
	v := impl.NewLayerDigest()
	cases := []impl.Digest{
		"sha256:abc",
		impl.Digest("md5:" + strings.Repeat("a", 64)),
		impl.Digest("sha256:" + strings.Repeat("z", 64)),
	}
	for _, tc := range cases {
		if _, err := v.ExpectedDigest(impl.Descriptor{Digest: tc}); !errors.Is(err, impl.ErrInvalidDigest) {
			t.Fatalf("digest %q: want ErrInvalidDigest, got %v", tc, err)
		}
	}
}

func TestDedupKeepsUniqueOrder(t *testing.T) {
	v := impl.NewLayerDigest()
	da, db, dc := hexDigest("layer-a"), hexDigest("layer-b"), hexDigest("layer-c")
	layers := []impl.Descriptor{{Digest: da}, {Digest: db}, {Digest: dc}}
	got, removed := v.Dedup(layers)
	if removed != 0 {
		t.Fatalf("removed = %d, want 0", removed)
	}
	if len(got) != 3 || got[0].Digest != da || got[1].Digest != db || got[2].Digest != dc {
		t.Fatalf("dedup result = %+v, want original order", got)
	}
}

func TestVerifyChainAcceptsValidManifest(t *testing.T) {
	v := impl.NewLayerDigest()
	m := impl.Manifest{
		Config: configDesc([]byte(`{"architecture":"amd64"}`)),
		Layers: []impl.Descriptor{
			plainLayer([]byte("layer one")),
			plainLayer([]byte("layer two")),
		},
	}
	if err := v.VerifyChain(m); err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
}

func TestVerifyChainRejectsTooManyLayers(t *testing.T) {
	v := impl.NewLayerDigest()
	if err := v.MaxLayers(1); err != nil {
		t.Fatalf("MaxLayers: %v", err)
	}
	m := impl.Manifest{
		Config: configDesc([]byte(`{"architecture":"amd64"}`)),
		Layers: []impl.Descriptor{
			plainLayer([]byte("layer one")),
			plainLayer([]byte("layer two")),
		},
	}
	if err := v.VerifyChain(m); !errors.Is(err, impl.ErrTooManyLayers) {
		t.Fatalf("want ErrTooManyLayers, got %v", err)
	}
}

func TestVerifyChainRejectsBadDigest(t *testing.T) {
	v := impl.NewLayerDigest()
	m := impl.Manifest{
		Config: configDesc([]byte(`{"architecture":"amd64"}`)),
		Layers: []impl.Descriptor{{MediaType: impl.MediaTypeLayerTar, Digest: "sha256:xyz", Size: 3}},
	}
	if err := v.VerifyChain(m); !errors.Is(err, impl.ErrInvalidDigest) {
		t.Fatalf("want ErrInvalidDigest, got %v", err)
	}
}

func TestVerifyManifestVerifiesGzipLayers(t *testing.T) {
	v := impl.NewLayerDigest()
	src := newSource()
	cfg := []byte(`{"architecture":"amd64"}`)
	src.add(cfg)
	layer1, blob1 := gzipLayer(t, []byte("gzip layer payload"))
	src.add(blob1)
	layer2 := plainLayer([]byte("plain layer payload"))
	src.add([]byte("plain layer payload"))
	m := impl.Manifest{Config: configDesc(cfg), Layers: []impl.Descriptor{layer1, layer2}}
	rep, err := v.VerifyManifest(m, src)
	if err != nil {
		t.Fatalf("VerifyManifest: %v", err)
	}
	if rep.Layers != 2 || rep.Deduped != 0 || rep.Opened != 3 {
		t.Fatalf("report = %+v, want layers=2 deduped=0 opened=3", rep)
	}
	wantSize := int64(len(cfg)) + layer1.Size + layer2.Size
	if rep.TotalSize != wantSize {
		t.Fatalf("total size = %d, want %d", rep.TotalSize, wantSize)
	}
}

func TestVerifyManifestRejectsDigestMismatch(t *testing.T) {
	v := impl.NewLayerDigest()
	src := newSource()
	cfg := []byte(`{"architecture":"amd64"}`)
	src.add(cfg)
	blob := []byte("actual layer content")
	desc := impl.Descriptor{
		MediaType: impl.MediaTypeLayerTar,
		Digest:    hexDigest("declared other content"),
		Size:      int64(len(blob)),
	}
	src.blobs[desc.Digest] = blob
	m := impl.Manifest{Config: configDesc(cfg), Layers: []impl.Descriptor{desc}}
	rep, err := v.VerifyManifest(m, src)
	if !errors.Is(err, impl.ErrDigestMismatch) {
		t.Fatalf("want ErrDigestMismatch, got %v", err)
	}
	if rep != (impl.Report{}) {
		t.Fatalf("report = %+v, want zero value", rep)
	}
}

func TestVerifyManifestRejectsDiffIDMismatch(t *testing.T) {
	v := impl.NewLayerDigest()
	src := newSource()
	cfg := []byte(`{"architecture":"amd64"}`)
	src.add(cfg)
	layer, blob := gzipLayer(t, []byte("gzip payload content"))
	layer.DiffID = hexDigest("other uncompressed content")
	src.add(blob)
	m := impl.Manifest{Config: configDesc(cfg), Layers: []impl.Descriptor{layer}}
	rep, err := v.VerifyManifest(m, src)
	if !errors.Is(err, impl.ErrDiffIDMismatch) {
		t.Fatalf("want ErrDiffIDMismatch, got %v", err)
	}
	if rep != (impl.Report{}) {
		t.Fatalf("report = %+v, want zero value", rep)
	}
}
