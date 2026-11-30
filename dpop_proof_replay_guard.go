package task

import (
	"errors"
	"sync"
	"time"
)

const (
	AlgES256 = "ES256"
	AlgRS256 = "RS256"
	ProofTyp = "dpop+jwt"

	ReplayWindow  = 300 * time.Second
	MaxJTIRecords = 1024
	PastSkew      = 300 * time.Second
	FutureSkew    = 60 * time.Second
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrMalformedProof      = errors.New("malformed proof")
	ErrUnsupportedAlg      = errors.New("unsupported proof algorithm")
	ErrInvalidTyp          = errors.New("invalid proof typ")
	ErrFingerprintMismatch = errors.New("token fingerprint mismatch")
	ErrMethodMismatch      = errors.New("proof method mismatch")
	ErrTargetMismatch      = errors.New("proof target mismatch")
	ErrProofExpired        = errors.New("proof outside freshness window")
	ErrProofReplay         = errors.New("proof replay detected")
	ErrReplayCapacity      = errors.New("replay record capacity exceeded")
	ErrNonceInvalid        = errors.New("nonce invalid")
)

// HTTPRequest is the inbound request the proof is bound to.
type HTTPRequest struct {
	Method  string
	URL     string
	Headers map[string]string
}

// AccessToken is the token whose cnf.jkt must match the proof key.
type AccessToken struct {
	Value  string
	CNFJKT string
}

// ProofClaims is the verified payload of a proof.
type ProofClaims struct {
	JKT   string
	JTI   string
	HTM   string
	HTU   string
	IAT   time.Time
	Nonce string
}

// Proof is a decoded proof header plus its claims.
type Proof struct {
	Alg    string
	Typ    string
	JWK    string
	JKT    string
	Claims ProofClaims
}

// ReplayRecord is one consumed proof identifier.
type ReplayRecord struct {
	JKT    string
	JTI    string
	SeenAt time.Time
}

// ReplayState is the full snapshot of the replay ledger.
type ReplayState struct {
	Records map[string]ReplayRecord
	Nonces  map[string]string
}

// DPoPGuard verifies proofs and tracks replay identifiers.
type DPoPGuard struct {
	mu    sync.Mutex
	clock func() time.Time
}

// NewDPoPGuard builds a proof guard.
func NewDPoPGuard(clock func() time.Time) *DPoPGuard {
	return &DPoPGuard{clock: clock}
}

// ParseProof decodes the compact serialization into a Proof.
func ParseProof(raw string) (Proof, error) { return Proof{}, errNotImplemented }

// CanonicalHTU normalizes a request URL for htu comparison.
func CanonicalHTU(raw string) (string, error) { return "", errNotImplemented }

// JKTFromJWK derives the lowercase SHA-256 hex thumbprint of a JWK.
func JKTFromJWK(jwk string) (string, error) { return "", errNotImplemented }

// Verify validates a proof against the request and access token.
func (g *DPoPGuard) Verify(proof string, req HTTPRequest, token AccessToken) (ProofClaims, error) {
	return ProofClaims{}, errNotImplemented
}

// Consume records a proof identifier in the replay window.
func (g *DPoPGuard) Consume(jkt, jti string) error { return errNotImplemented }

// IssueNonce issues a challenge nonce for a key thumbprint.
func (g *DPoPGuard) IssueNonce(jkt string) (string, error) { return "", errNotImplemented }

// CheckNonce compares a nonce with the last one issued for a key thumbprint.
func (g *DPoPGuard) CheckNonce(jkt, nonce string) error { return errNotImplemented }

// Sweep drops replay records older than the window.
func (g *DPoPGuard) Sweep(now time.Time) int { return 0 }

// RecordCount counts live replay records of one key thumbprint.
func (g *DPoPGuard) RecordCount(jkt string) int { return 0 }

// Snapshot returns a deep copy of the replay ledger.
func (g *DPoPGuard) Snapshot() (ReplayState, error) {
	return ReplayState{}, errNotImplemented
}

// Restore replaces the replay ledger with a snapshot.
func (g *DPoPGuard) Restore(s ReplayState) error { return errNotImplemented }
