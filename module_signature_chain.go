package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrUnsigned        = errors.New("module is unsigned")
	ErrBadSignature    = errors.New("signature verification failed")
	ErrChainUnanchored = errors.New("certificate chain has no anchor")
	ErrRevoked         = errors.New("signer certificate revoked")
	ErrInvalidCert     = errors.New("invalid certificate encoding")
)

// Fingerprint is the SHA-256 digest of a certificate.
type Fingerprint [32]byte

// SigVerdict is the outcome of a signature check.
type SigVerdict int

const (
	VerdictAllow SigVerdict = iota
	VerdictWarning
	VerdictReject
)

// ModuleImage is one kernel module image awaiting signature checks.
type ModuleImage struct {
	Name      string
	Payload   []byte
	Signature []byte
	Signer    []byte
	Chain     [][]byte
}

// Keyring is a set of trusted certificates supplied by the caller.
type Keyring struct {
	Certs [][]byte
}

// SignedModule verifies module signatures against a trust set.
type SignedModule struct {
	mu      sync.RWMutex
	enforce bool
	epoch   uint64
	trusted map[Fingerprint]struct{}
	revoked map[Fingerprint]struct{}
}

// NewSignedModule returns an empty verifier in warning mode.
func NewSignedModule() *SignedModule { return &SignedModule{} }

// SetEnforce toggles enforcement of signature failures.
func (m *SignedModule) SetEnforce(on bool) error { return errNotImplemented }

// Enforce reports whether enforcement is on.
func (m *SignedModule) Enforce() bool { return false }

// TrustEpoch returns the current trust epoch.
func (m *SignedModule) TrustEpoch() uint64 { return 0 }

// AddTrusted adds a certificate to the trust set.
func (m *SignedModule) AddTrusted(cert []byte) error { return errNotImplemented }

// Revoke marks a signer fingerprint as revoked.
func (m *SignedModule) Revoke(fp Fingerprint) error { return errNotImplemented }

// Verify checks the signature and trust chain of img.
func (m *SignedModule) Verify(img ModuleImage, kr Keyring) (SigVerdict, error) {
	return VerdictAllow, errNotImplemented
}

// Explain renders the human readable meaning of a verdict.
func (m *SignedModule) Explain(v SigVerdict) string { return "" }

// Fingerprint returns the signer certificate fingerprint of img.
func (m *SignedModule) Fingerprint(img ModuleImage) (Fingerprint, error) {
	return Fingerprint{}, errNotImplemented
}

// String renders the fingerprint as lowercase hex.
func (f Fingerprint) String() string { return "" }

// String names the verdict.
func (v SigVerdict) String() string { return "" }
