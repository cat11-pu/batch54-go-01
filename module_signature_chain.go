package task

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"sync"
)

var (
	ErrUnsigned        = errors.New("module is unsigned")
	ErrBadSignature    = errors.New("signature verification failed")
	ErrChainUnanchored = errors.New("certificate chain has no anchor")
	ErrRevoked         = errors.New("signer certificate revoked")
	ErrInvalidCert     = errors.New("invalid certificate encoding")
)

const certEncodingSize = 64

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

type parsedCert struct {
	fingerprint Fingerprint
	subject     Fingerprint
	issuer      Fingerprint
}

type verdictCacheKey struct {
	epoch   uint64
	enforce bool
	input   Fingerprint
}

type cachedVerdict struct {
	verdict SigVerdict
	err     error
}

// SignedModule verifies module signatures against a trust set.
type SignedModule struct {
	mu              sync.RWMutex
	enforce         bool
	epoch           uint64
	trusted         map[Fingerprint]struct{}
	trustedSubjects map[Fingerprint]struct{}
	revoked         map[Fingerprint]struct{}
	cache           map[verdictCacheKey]cachedVerdict
}

// NewSignedModule returns an empty verifier in warning mode.
func NewSignedModule() *SignedModule {
	return &SignedModule{
		trusted:         make(map[Fingerprint]struct{}),
		trustedSubjects: make(map[Fingerprint]struct{}),
		revoked:         make(map[Fingerprint]struct{}),
		cache:           make(map[verdictCacheKey]cachedVerdict),
	}
}

// SetEnforce toggles enforcement of signature failures.
func (m *SignedModule) SetEnforce(on bool) error {
	m.mu.Lock()
	m.enforce = on
	m.mu.Unlock()
	return nil
}

// Enforce reports whether enforcement is on.
func (m *SignedModule) Enforce() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.enforce
}

// TrustEpoch returns the current trust epoch.
func (m *SignedModule) TrustEpoch() uint64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.epoch
}

// AddTrusted adds a certificate to the trust set.
func (m *SignedModule) AddTrusted(cert []byte) error {
	parsed, err := parseCert(cert)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.trusted == nil {
		m.trusted = make(map[Fingerprint]struct{})
	}
	if _, exists := m.trusted[parsed.fingerprint]; exists {
		return nil
	}
	if m.trustedSubjects == nil {
		m.trustedSubjects = make(map[Fingerprint]struct{})
	}

	m.trusted[parsed.fingerprint] = struct{}{}
	m.trustedSubjects[parsed.subject] = struct{}{}
	m.epoch++
	return nil
}

// Revoke marks a signer fingerprint as revoked.
func (m *SignedModule) Revoke(fp Fingerprint) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.revoked == nil {
		m.revoked = make(map[Fingerprint]struct{})
	}
	if _, exists := m.revoked[fp]; exists {
		return nil
	}

	m.revoked[fp] = struct{}{}
	m.epoch++
	return nil
}

// Verify checks the signature and trust chain of img.
func (m *SignedModule) Verify(img ModuleImage, kr Keyring) (SigVerdict, error) {
	input := verdictInputDigest(img, kr)

	m.mu.RLock()
	enforce := m.enforce
	epoch := m.epoch
	if cached, ok := m.cache[verdictCacheKey{epoch: epoch, enforce: enforce, input: input}]; ok {
		m.mu.RUnlock()
		return cached.verdict, cached.err
	}

	trusted := cloneSet(m.trusted)
	trustedSubjects := cloneSet(m.trustedSubjects)
	revoked := cloneSet(m.revoked)
	m.mu.RUnlock()

	verdict, err := verifyWithSnapshot(img, kr, enforce, trusted, trustedSubjects, revoked)

	m.mu.Lock()
	if m.epoch == epoch && m.enforce == enforce {
		if m.cache == nil {
			m.cache = make(map[verdictCacheKey]cachedVerdict)
		}
		if len(m.cache) >= 256 {
			for key := range m.cache {
				delete(m.cache, key)
				break
			}
		}
		m.cache[verdictCacheKey{epoch: epoch, enforce: enforce, input: input}] = cachedVerdict{
			verdict: verdict,
			err:     err,
		}
	}
	m.mu.Unlock()

	return verdict, err
}

func verifyWithSnapshot(
	img ModuleImage,
	kr Keyring,
	enforce bool,
	trusted map[Fingerprint]struct{},
	trustedSubjects map[Fingerprint]struct{},
	revoked map[Fingerprint]struct{},
) (SigVerdict, error) {
	// Unsigned modules must be diagnosed before inspecting the chain.
	if len(img.Signer) == 0 {
		if enforce {
			return VerdictReject, ErrUnsigned
		}
		return VerdictWarning, nil
	}

	payloadSum := sha256.Sum256(img.Payload)
	if !bytes.Equal(payloadSum[:], img.Signature) {
		return VerdictReject, ErrBadSignature
	}

	signer, err := parseCert(img.Signer)
	if err != nil {
		return VerdictReject, err
	}
	if _, isRevoked := revoked[signer.fingerprint]; isRevoked {
		return VerdictReject, ErrRevoked
	}

	chain, err := parseCerts(img.Chain)
	if err != nil {
		return VerdictReject, err
	}
	keyringCerts, err := parseCerts(kr.Certs)
	if err != nil {
		return VerdictReject, err
	}

	// The caller keyring and the managed trust set are a union.
	for _, cert := range keyringCerts {
		trusted[cert.fingerprint] = struct{}{}
		trustedSubjects[cert.subject] = struct{}{}
	}

	if chainAnchored(signer, chain, trusted, trustedSubjects) {
		return VerdictAllow, nil
	}
	if enforce {
		return VerdictReject, ErrChainUnanchored
	}
	return VerdictWarning, nil
}

func chainAnchored(
	signer parsedCert,
	chain []parsedCert,
	trusted map[Fingerprint]struct{},
	trustedSubjects map[Fingerprint]struct{},
) bool {
	current := signer
	hops := 0

	for {
		if _, ok := trusted[current.fingerprint]; ok {
			return true
		}

		next := -1
		for i := range chain {
			if chain[i].subject == current.issuer {
				next = i
				break
			}
		}
		if next < 0 {
			_, ok := trustedSubjects[current.issuer]
			return ok
		}

		// A path longer than the supplied chain cannot anchor. This also
		// terminates cycles without requiring a separate visited set.
		if hops >= len(chain) {
			return false
		}
		current = chain[next]
		hops++
	}
}

func parseCert(raw []byte) (parsedCert, error) {
	if len(raw) != certEncodingSize {
		return parsedCert{}, ErrInvalidCert
	}

	var cert parsedCert
	cert.fingerprint = sha256.Sum256(raw)
	copy(cert.subject[:], raw[:32])
	copy(cert.issuer[:], raw[32:])
	return cert, nil
}

func parseCerts(rawCerts [][]byte) ([]parsedCert, error) {
	certs := make([]parsedCert, 0, len(rawCerts))
	for _, raw := range rawCerts {
		cert, err := parseCert(raw)
		if err != nil {
			return nil, err
		}
		certs = append(certs, cert)
	}
	return certs, nil
}

func cloneSet(src map[Fingerprint]struct{}) map[Fingerprint]struct{} {
	dst := make(map[Fingerprint]struct{}, len(src))
	for fp := range src {
		dst[fp] = struct{}{}
	}
	return dst
}

func verdictInputDigest(img ModuleImage, kr Keyring) Fingerprint {
	hasher := sha256.New()
	writeBytes := func(data []byte) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(data)))
		_, _ = hasher.Write(size[:])
		_, _ = hasher.Write(data)
	}

	writeBytes(img.Payload)
	writeBytes(img.Signature)
	writeBytes(img.Signer)

	var count [8]byte
	binary.BigEndian.PutUint64(count[:], uint64(len(img.Chain)))
	_, _ = hasher.Write(count[:])
	for _, cert := range img.Chain {
		writeBytes(cert)
	}

	binary.BigEndian.PutUint64(count[:], uint64(len(kr.Certs)))
	_, _ = hasher.Write(count[:])
	for _, cert := range kr.Certs {
		writeBytes(cert)
	}

	var digest Fingerprint
	copy(digest[:], hasher.Sum(nil))
	return digest
}

// Explain renders the human readable meaning of a verdict.
func (m *SignedModule) Explain(v SigVerdict) string {
	switch v {
	case VerdictAllow:
		return "signature trusted"
	case VerdictWarning:
		return "signature accepted with warning"
	case VerdictReject:
		return "signature rejected"
	default:
		return "unknown verdict"
	}
}

// Fingerprint returns the signer certificate fingerprint of img.
func (m *SignedModule) Fingerprint(img ModuleImage) (Fingerprint, error) {
	if len(img.Signer) == 0 {
		return Fingerprint{}, ErrUnsigned
	}
	if len(img.Signer) != certEncodingSize {
		return Fingerprint{}, ErrInvalidCert
	}
	return sha256.Sum256(img.Signer), nil
}

// String renders the fingerprint as lowercase hex.
func (f Fingerprint) String() string {
	return hex.EncodeToString(f[:])
}

// String names the verdict.
func (v SigVerdict) String() string {
	switch v {
	case VerdictAllow:
		return "allow"
	case VerdictWarning:
		return "warning"
	case VerdictReject:
		return "reject"
	default:
		return "unknown"
	}
}
