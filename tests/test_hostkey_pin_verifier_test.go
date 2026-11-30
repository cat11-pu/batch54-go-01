package task

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-d-30"
)

const (
	blobA = "AAAAC3NzaC1lZDI1NTE5AAAAIKq7"
	blobB = "AAAAC3NzaC1lZDI1NTE5AAAAIAA0"
)

func mustBlob(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("decode blob %q: %v", s, err)
	}
	return b
}

func parseHosts(t *testing.T, p *impl.HostKeyPin, raw string) *impl.KnownHosts {
	t.Helper()
	hs, err := p.ParseKnownHosts([]byte(raw))
	if err != nil {
		t.Fatalf("parse known_hosts: %v", err)
	}
	if hs == nil {
		t.Fatalf("parse returned nil known_hosts")
	}
	return hs
}

func TestParseKnownHostsPlainEntry(t *testing.T) {
	p := impl.NewHostKeyPin()
	hs := parseHosts(t, p, "example.com ssh-ed25519 "+blobA+"\n")
	if len(hs.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(hs.Entries))
	}
	if hs.Entries[0].Algorithm != "ssh-ed25519" {
		t.Fatalf("algorithm = %q", hs.Entries[0].Algorithm)
	}
	if hs.Entries[0].Hashed {
		t.Fatalf("plain entry marked hashed")
	}
	if got := p.Entries("example.com"); len(got) != 1 {
		t.Fatalf("entries for host = %d, want 1", len(got))
	}
}

func TestParseKnownHostsRejectsMalformedLine(t *testing.T) {
	p := impl.NewHostKeyPin()
	if _, err := p.ParseKnownHosts([]byte("example.com\n")); !errors.Is(err, impl.ErrInvalidLine) {
		t.Fatalf("want ErrInvalidLine, got %v", err)
	}
	if _, err := p.ParseKnownHosts([]byte("example.com ssh-ed25519 !!!bad\n")); !errors.Is(err, impl.ErrInvalidLine) {
		t.Fatalf("bad blob: want ErrInvalidLine, got %v", err)
	}
}

func TestParseKnownHostsRejectsUnknownMarker(t *testing.T) {
	p := impl.NewHostKeyPin()
	_, err := p.ParseKnownHosts([]byte("@bogus example.com ssh-ed25519 " + blobA + "\n"))
	if !errors.Is(err, impl.ErrUnknownMarker) {
		t.Fatalf("want ErrUnknownMarker, got %v", err)
	}
}

func TestParseKnownHostsSkipsCommentsAndBlanks(t *testing.T) {
	p := impl.NewHostKeyPin()
	hs := parseHosts(t, p, "# 主机密钥\n\nexample.com ssh-ed25519 "+blobA+"\n\n")
	if len(hs.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(hs.Entries))
	}
}

func TestHashHostProducesHashedForm(t *testing.T) {
	p := impl.NewHostKeyPin()
	h, err := p.HashHost("example.com")
	if err != nil {
		t.Fatalf("hash host: %v", err)
	}
	parts := strings.Split(h, "|")
	if len(parts) != 4 || parts[0] != "" || parts[1] != "1" {
		t.Fatalf("hashed host = %q, want |1|salt|hash", h)
	}
	if parts[2] == "" || parts[3] == "" {
		t.Fatalf("hashed host = %q has empty salt or hash", h)
	}
}

func TestVerifyMatchesPlainEntry(t *testing.T) {
	p := impl.NewHostKeyPin()
	parseHosts(t, p, "example.com ssh-ed25519 "+blobA+"\n")
	v, err := p.Verify("example.com", 22, "ssh-ed25519", mustBlob(t, blobA))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !v.OK() || v.Status != impl.VerdictOK {
		t.Fatalf("verdict = %+v, want ok", v)
	}
	if v.Fingerprint == "" {
		t.Fatalf("verdict fingerprint is empty")
	}
}

func TestVerifyMatchesHashedEntry(t *testing.T) {
	p := impl.NewHostKeyPin()
	hashed, err := p.HashHost("hashed.example")
	if err != nil {
		t.Fatalf("hash host: %v", err)
	}
	parseHosts(t, p, hashed+" ssh-ed25519 "+blobA+"\n")
	v, err := p.Verify("hashed.example", 22, "ssh-ed25519", mustBlob(t, blobA))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !v.OK() {
		t.Fatalf("verdict = %+v, want ok for hashed entry", v)
	}
}

func TestVerifyWrongBlobDenied(t *testing.T) {
	p := impl.NewHostKeyPin()
	parseHosts(t, p, "example.com ssh-ed25519 "+blobA+"\n")
	v, err := p.Verify("example.com", 22, "ssh-ed25519", mustBlob(t, blobB))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if v.OK() || v.Status != impl.VerdictDeny {
		t.Fatalf("verdict = %+v, want deny", v)
	}
}

func TestVerifyUnknownHostReturnsErrUnknownHost(t *testing.T) {
	p := impl.NewHostKeyPin()
	parseHosts(t, p, "example.com ssh-ed25519 "+blobA+"\n")
	_, err := p.Verify("absent.example", 22, "ssh-ed25519", mustBlob(t, blobA))
	if !errors.Is(err, impl.ErrUnknownHost) {
		t.Fatalf("want ErrUnknownHost, got %v", err)
	}
}

func TestPinThenVerifyPinnedFingerprint(t *testing.T) {
	p := impl.NewHostKeyPin()
	parseHosts(t, p, "other.example ssh-ed25519 "+blobB+"\n")
	otherEntries := p.Entries("other.example")
	if len(otherEntries) != 1 || otherEntries[0].Fingerprint == "" {
		t.Fatalf("other entries = %+v", otherEntries)
	}
	pinned := otherEntries[0].Fingerprint

	parseHosts(t, p, "pinned.example ssh-ed25519 "+blobA+"\n")
	if err := p.Pin("pinned.example", pinned); err != nil {
		t.Fatalf("pin: %v", err)
	}
	v, err := p.Verify("pinned.example", 22, "ssh-ed25519", mustBlob(t, blobB))
	if err != nil {
		t.Fatalf("verify pinned: %v", err)
	}
	if !v.OK() || v.Fingerprint != pinned {
		t.Fatalf("verdict = %+v, want ok with %q", v, pinned)
	}
	v, err = p.Verify("pinned.example", 22, "ssh-ed25519", mustBlob(t, blobA))
	if err != nil {
		t.Fatalf("verify unpinned: %v", err)
	}
	if v.OK() {
		t.Fatalf("verdict = %+v, want deny for unpinned key", v)
	}
}

func TestPinRejectsInvalidFingerprint(t *testing.T) {
	p := impl.NewHostKeyPin()
	if err := p.Pin("example.com", impl.Fingerprint("not-a-fingerprint")); !errors.Is(err, impl.ErrInvalidFingerprint) {
		t.Fatalf("want ErrInvalidFingerprint, got %v", err)
	}
}

func TestAllowAlgorithmsRejectsEmptyList(t *testing.T) {
	p := impl.NewHostKeyPin()
	if err := p.AllowAlgorithms(nil); !errors.Is(err, impl.ErrInvalidAlgorithm) {
		t.Fatalf("want ErrInvalidAlgorithm, got %v", err)
	}
	if err := p.AllowAlgorithms([]string{"", "ssh-ed25519"}); !errors.Is(err, impl.ErrInvalidAlgorithm) {
		t.Fatalf("empty name: want ErrInvalidAlgorithm, got %v", err)
	}
}

func TestAllowAlgorithmsAcceptsSupported(t *testing.T) {
	p := impl.NewHostKeyPin()
	if err := p.AllowAlgorithms([]string{"ssh-ed25519", "ssh-rsa"}); err != nil {
		t.Fatalf("allow algorithms: %v", err)
	}
}

func TestEntriesListsMultipleAlgorithms(t *testing.T) {
	p := impl.NewHostKeyPin()
	parseHosts(t, p, "example.com ssh-ed25519 "+blobA+"\nexample.com ssh-rsa "+blobB+"\n")
	got := p.Entries("example.com")
	if len(got) != 2 {
		t.Fatalf("entries = %d, want 2", len(got))
	}
	if got[0].Algorithm == got[1].Algorithm {
		t.Fatalf("algorithms = %q,%q, want two distinct", got[0].Algorithm, got[1].Algorithm)
	}
}

func TestVerifyRejectsEmptyBlob(t *testing.T) {
	p := impl.NewHostKeyPin()
	parseHosts(t, p, "example.com ssh-ed25519 "+blobA+"\n")
	_, err := p.Verify("example.com", 22, "ssh-ed25519", nil)
	if !errors.Is(err, impl.ErrInvalidBlob) {
		t.Fatalf("want ErrInvalidBlob, got %v", err)
	}
}
