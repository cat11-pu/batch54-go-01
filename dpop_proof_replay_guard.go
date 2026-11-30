package task

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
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
	mu      sync.Mutex
	clock   func() time.Time
	records map[string]ReplayRecord
	nonces  map[string]string
}

// NewDPoPGuard builds a proof guard.
func NewDPoPGuard(clock func() time.Time) *DPoPGuard {
	return &DPoPGuard{
		clock:   clock,
		records: make(map[string]ReplayRecord),
		nonces:  make(map[string]string),
	}
}

// ParseProof decodes the compact serialization into a Proof.
func ParseProof(raw string) (Proof, error) {
	segments := strings.Split(raw, ".")
	if len(segments) != 3 {
		return Proof{}, ErrMalformedProof
	}
	for _, segment := range segments {
		if segment == "" {
			return Proof{}, ErrMalformedProof
		}
	}

	headerBytes, err := decodeProofSegment(segments[0])
	if err != nil {
		return Proof{}, ErrMalformedProof
	}
	payloadBytes, err := decodeProofSegment(segments[1])
	if err != nil {
		return Proof{}, ErrMalformedProof
	}
	if _, err := decodeProofSegment(segments[2]); err != nil {
		return Proof{}, ErrMalformedProof
	}

	var header struct {
		Alg string          `json:"alg"`
		Typ string          `json:"typ"`
		JWK json.RawMessage `json:"jwk"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return Proof{}, ErrMalformedProof
	}
	if header.Alg != AlgES256 && header.Alg != AlgRS256 {
		return Proof{}, ErrUnsupportedAlg
	}
	if header.Typ != ProofTyp {
		return Proof{}, ErrInvalidTyp
	}
	if len(header.JWK) == 0 {
		return Proof{}, ErrMalformedProof
	}
	jkt, err := JKTFromJWK(string(header.JWK))
	if err != nil {
		return Proof{}, ErrMalformedProof
	}

	var payload struct {
		JTI   *string `json:"jti"`
		HTM   *string `json:"htm"`
		HTU   *string `json:"htu"`
		IAT   *int64  `json:"iat"`
		Nonce *string `json:"nonce"`
	}
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return Proof{}, ErrMalformedProof
	}
	if payload.JTI == nil || payload.HTM == nil || payload.HTU == nil || payload.IAT == nil {
		return Proof{}, ErrMalformedProof
	}
	if *payload.JTI == "" || *payload.HTM == "" || *payload.HTU == "" {
		return Proof{}, ErrMalformedProof
	}

	claims := ProofClaims{
		JKT: jkt,
		JTI: *payload.JTI,
		HTM: *payload.HTM,
		HTU: *payload.HTU,
		IAT: time.Unix(*payload.IAT, 0).UTC(),
	}
	if payload.Nonce != nil {
		claims.Nonce = *payload.Nonce
	}

	return Proof{
		Alg:    header.Alg,
		Typ:    header.Typ,
		JWK:    string(header.JWK),
		JKT:    jkt,
		Claims: claims,
	}, nil
}

func decodeProofSegment(segment string) ([]byte, error) {
	if decoded, err := base64.RawURLEncoding.DecodeString(segment); err == nil {
		return decoded, nil
	}
	if decoded, err := base64.URLEncoding.DecodeString(segment); err == nil {
		return decoded, nil
	}
	return nil, ErrMalformedProof
}

// CanonicalHTU normalizes a request URL for htu comparison.
func CanonicalHTU(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", ErrMalformedProof
	}

	scheme := strings.ToLower(parsed.Scheme)
	port := parsed.Port()
	host := strings.ToLower(parsed.Host)
	if port != "" && isDefaultPort(scheme, port) {
		host = strings.TrimSuffix(host, ":"+port)
	}

	parsed.Scheme = scheme
	parsed.Host = host
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.ForceQuery = false

	return parsed.String(), nil
}

func isDefaultPort(scheme, port string) bool {
	portNumber, err := strconv.Atoi(port)
	if err != nil {
		return false
	}
	switch scheme {
	case "http":
		return portNumber == 80
	case "https":
		return portNumber == 443
	default:
		return false
	}
}

// JKTFromJWK derives the lowercase SHA-256 hex thumbprint of a JWK.
func JKTFromJWK(jwk string) (string, error) {
	if strings.TrimSpace(jwk) == "" || !json.Valid([]byte(jwk)) {
		return "", ErrMalformedProof
	}
	var value any
	if err := json.Unmarshal([]byte(jwk), &value); err != nil {
		return "", ErrMalformedProof
	}
	if _, ok := value.(map[string]any); !ok {
		return "", ErrMalformedProof
	}

	sum := sha256.Sum256([]byte(jwk))
	return hex.EncodeToString(sum[:]), nil
}

// Verify validates a proof against the request and access token.
func (g *DPoPGuard) Verify(proof string, req HTTPRequest, token AccessToken) (ProofClaims, error) {
	parsed, err := ParseProof(proof)
	if err != nil {
		return ProofClaims{}, err
	}

	now := g.now()
	if parsed.Claims.IAT.Before(now.Add(-PastSkew)) || parsed.Claims.IAT.After(now.Add(FutureSkew)) {
		return ProofClaims{}, ErrProofExpired
	}
	if token.Value == "" || token.CNFJKT == "" || token.CNFJKT != parsed.JKT {
		return ProofClaims{}, ErrFingerprintMismatch
	}
	if canonicalMethod(parsed.Claims.HTM) != canonicalMethod(req.Method) {
		return ProofClaims{}, ErrMethodMismatch
	}

	proofTarget, err := CanonicalHTU(parsed.Claims.HTU)
	if err != nil {
		return ProofClaims{}, ErrTargetMismatch
	}
	requestTarget, err := CanonicalHTU(req.URL)
	if err != nil {
		return ProofClaims{}, ErrTargetMismatch
	}
	if proofTarget != requestTarget {
		return ProofClaims{}, ErrTargetMismatch
	}

	if err := g.consumeAt(parsed.JKT, parsed.Claims.JTI, now); err != nil {
		return ProofClaims{}, err
	}
	return parsed.Claims, nil
}

func canonicalMethod(method string) string {
	return strings.ToUpper(strings.TrimSpace(method))
}

// Consume records a proof identifier in the replay window.
func (g *DPoPGuard) Consume(jkt, jti string) error {
	return g.consumeAt(jkt, jti, g.now())
}

func (g *DPoPGuard) consumeAt(jkt, jti string, now time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.records == nil {
		g.records = make(map[string]ReplayRecord)
	}
	g.purgeExpiredJKT(jkt, now)

	key := replayKey(jkt, jti)
	if record, exists := g.records[key]; exists && !expiredAt(record.SeenAt, now) {
		return ErrProofReplay
	}

	count := 0
	for _, record := range g.records {
		if record.JKT == jkt {
			count++
		}
	}
	if count >= MaxJTIRecords {
		return ErrReplayCapacity
	}

	g.records[key] = ReplayRecord{JKT: jkt, JTI: jti, SeenAt: now}
	return nil
}

func replayKey(jkt, jti string) string {
	return strconv.Itoa(len(jkt)) + ":" + jkt + jti
}

func expiredAt(seenAt, now time.Time) bool {
	return now.Sub(seenAt) > ReplayWindow
}

func (g *DPoPGuard) purgeExpiredJKT(jkt string, now time.Time) {
	for key, record := range g.records {
		if record.JKT == jkt && expiredAt(record.SeenAt, now) {
			delete(g.records, key)
		}
	}
}

// IssueNonce issues a challenge nonce for a key thumbprint.
func (g *DPoPGuard) IssueNonce(jkt string) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	nonce := base64.RawURLEncoding.EncodeToString(buf)

	g.mu.Lock()
	if g.nonces == nil {
		g.nonces = make(map[string]string)
	}
	g.nonces[jkt] = nonce
	g.mu.Unlock()

	return nonce, nil
}

// CheckNonce compares a nonce with the last one issued for a key thumbprint.
func (g *DPoPGuard) CheckNonce(jkt, nonce string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	expected, ok := g.nonces[jkt]
	if !ok || expected != nonce {
		return ErrNonceInvalid
	}
	return nil
}

// Sweep drops replay records older than the window.
func (g *DPoPGuard) Sweep(now time.Time) int {
	g.mu.Lock()
	defer g.mu.Unlock()

	removed := 0
	for key, record := range g.records {
		if expiredAt(record.SeenAt, now) {
			delete(g.records, key)
			removed++
		}
	}
	return removed
}

// RecordCount counts live replay records of one key thumbprint.
func (g *DPoPGuard) RecordCount(jkt string) int {
	now := g.now()

	g.mu.Lock()
	defer g.mu.Unlock()

	count := 0
	for _, record := range g.records {
		if record.JKT == jkt && !expiredAt(record.SeenAt, now) {
			count++
		}
	}
	return count
}

// Snapshot returns a deep copy of the replay ledger.
func (g *DPoPGuard) Snapshot() (ReplayState, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	state := ReplayState{
		Records: make(map[string]ReplayRecord, len(g.records)),
		Nonces:  make(map[string]string, len(g.nonces)),
	}
	for key, record := range g.records {
		state.Records[key] = record
	}
	for jkt, nonce := range g.nonces {
		state.Nonces[jkt] = nonce
	}
	return state, nil
}

// Restore replaces the replay ledger with a snapshot.
func (g *DPoPGuard) Restore(s ReplayState) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	records := make(map[string]ReplayRecord, len(s.Records))
	for _, record := range s.Records {
		records[replayKey(record.JKT, record.JTI)] = record
	}
	nonces := make(map[string]string, len(s.Nonces))
	for jkt, nonce := range s.Nonces {
		nonces[jkt] = nonce
	}

	g.records = records
	g.nonces = nonces

	return nil
}

func (g *DPoPGuard) now() time.Time {
	if g.clock == nil {
		return time.Time{}
	}
	return g.clock()
}
