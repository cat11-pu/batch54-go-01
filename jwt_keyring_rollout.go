package task

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// TokenTTL is the fixed lifetime of every token signed by the ring.
	TokenTTL = 300 * time.Second
	// RetireGracePeriod is added after the last issued token expires before
	// an epoch becomes eligible for retirement.
	RetireGracePeriod = 60 * time.Second
	// MaxPublishedKeys caps how many epochs may still verify tokens.
	MaxPublishedKeys = 3
)

const (
	stateStaged        = "staged"
	statePublished     = "published"
	stateSigning       = "signing"
	stateVerifyingOnly = "verifying_only"
	stateRetired       = "retired"
)

var (
	ErrGenerationRollback = errors.New("generation rollback")
	ErrKeyRingCapacity    = errors.New("key ring capacity exceeded")
	ErrRetireTooEarly     = errors.New("retire too early")
	ErrEpochNotFound      = errors.New("epoch not found")
	ErrInvalidTransition  = errors.New("invalid state transition")
	ErrNoSigningKey       = errors.New("no signing key available")
	ErrUnknownKey         = errors.New("unknown key")
	ErrInvalidToken       = errors.New("invalid token")
	ErrInvalidSignature   = errors.New("invalid signature")
	ErrTokenExpired       = errors.New("token expired")
	ErrRetiredEpochRevive = errors.New("retired epoch cannot be revived")
)

var kidPattern = regexp.MustCompile(`^k([1-9][0-9]*)-([0-9a-f]{8})$`)

// KeyRingEpoch is one signing key generation and its lifecycle state.
type KeyRingEpoch struct {
	Generation   int
	Kid          string
	PublicKey    []byte
	State        string
	StagedAt     time.Time
	PublishedAt  time.Time
	LastSignedAt time.Time
}

// JWK is one entry of the published key set.
type JWK struct {
	Kty string
	Use string
	Kid string
	Alg string
	N   string
}

// Claims is the decoded payload of a token issued by the ring.
type Claims struct {
	Subject    string    `json:"subject"`
	KeyID      string    `json:"kid"`
	Generation int       `json:"gen"`
	IssuedAt   time.Time `json:"iat"`
	ExpiresAt  time.Time `json:"exp"`
}

// RingState is the portable form of the whole key ring.
type RingState struct {
	Epochs  []KeyRingEpoch
	Current int
}

// KeyRingRollout drives the generation rollout of JWT signing keys.
type KeyRingRollout struct {
	clock func() time.Time

	mu           sync.Mutex
	epochs       map[int]*KeyRingEpoch
	kids         map[string]int
	retired      map[int]bool
	current      int
	maxPublished int
}

// NewKeyRingRollout builds an empty key ring driven by clock.
func NewKeyRingRollout(clock func() time.Time) *KeyRingRollout {
	if clock == nil {
		clock = time.Now
	}
	return &KeyRingRollout{
		clock:   clock,
		epochs:  make(map[int]*KeyRingEpoch),
		kids:    make(map[string]int),
		retired: make(map[int]bool),
	}
}

func (r *KeyRingRollout) now() time.Time {
	return r.clock()
}

func kidFor(gen int, pub []byte) string {
	sum := sha256.Sum256(pub)
	return fmt.Sprintf("k%d-%x", gen, sum[:4])
}

func cloneEpoch(ep *KeyRingEpoch) KeyRingEpoch {
	out := *ep
	out.PublicKey = append([]byte(nil), ep.PublicKey...)
	return out
}

func cloneEpochPtr(ep *KeyRingEpoch) *KeyRingEpoch {
	out := cloneEpoch(ep)
	return &out
}

func parseKid(kid string) (int, bool) {
	m := kidPattern.FindStringSubmatch(kid)
	if m == nil {
		return 0, false
	}
	gen, err := strconv.Atoi(m[1])
	if err != nil || gen <= 0 {
		return 0, false
	}
	return gen, true
}

func validState(state string) bool {
	switch state {
	case stateStaged, statePublished, stateSigning, stateVerifyingOnly, stateRetired:
		return true
	default:
		return false
	}
}

// verificationActive reports whether the epoch may still validate a token at
// now. An epoch that has never signed has no expiry boundary (nothing could
// have been issued from it yet), so it remains in the verification set.
func verificationActive(ep *KeyRingEpoch, now time.Time) bool {
	switch ep.State {
	case statePublished, stateSigning, stateVerifyingOnly:
		if ep.LastSignedAt.IsZero() {
			return true
		}
		return now.Before(ep.LastSignedAt.Add(TokenTTL))
	default:
		return false
	}
}

func macInput(kid string, payload []byte, issuedNano int64) []byte {
	in := make([]byte, 0, len(kid)+len(payload)+8+2)
	in = append(in, kid...)
	in = append(in, '.')
	in = append(in, payload...)
	in = append(in, '.')
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(issuedNano))
	in = append(in, ts[:]...)
	return in
}

func signatureBytes(kid string, pub, payload []byte, issuedNano int64) []byte {
	key := sha256.Sum256(pub)
	mac := hmac.New(sha256.New, key[:])
	mac.Write(macInput(kid, payload, issuedNano))
	out := make([]byte, 8, 8+sha256.Size)
	binary.BigEndian.PutUint64(out, uint64(issuedNano))
	out = append(out, mac.Sum(nil)...)
	return out
}

// Stage registers a new key generation without making it usable.
func (r *KeyRingRollout) Stage(gen int, pub []byte) (KeyRingEpoch, error) {
	if gen <= 0 {
		return KeyRingEpoch{}, ErrInvalidTransition
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.epochs[gen]; exists {
		return KeyRingEpoch{}, ErrInvalidTransition
	}
	if r.retired[gen] {
		return KeyRingEpoch{}, ErrRetiredEpochRevive
	}

	ep := &KeyRingEpoch{
		Generation: gen,
		Kid:        kidFor(gen, pub),
		PublicKey:  append([]byte(nil), pub...),
		State:      stateStaged,
		StagedAt:   r.now(),
	}
	r.epochs[gen] = ep
	r.kids[ep.Kid] = gen
	if gen > r.current {
		r.current = gen
	}
	return cloneEpoch(ep), nil
}

// Publish promotes a staged generation so that it can sign and verify.
func (r *KeyRingRollout) Publish(gen int) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	ep, exists := r.epochs[gen]
	if !exists {
		return ErrEpochNotFound
	}
	if ep.State != stateStaged || gen <= r.maxPublished {
		return ErrGenerationRollback
	}

	now := r.now()
	active := 0
	for _, other := range r.epochs {
		if verificationActive(other, now) {
			active++
		}
	}
	if active >= MaxPublishedKeys {
		return ErrKeyRingCapacity
	}

	ep.State = statePublished
	ep.PublishedAt = now
	if gen > r.maxPublished {
		r.maxPublished = gen
	}
	for _, other := range r.epochs {
		if other.Generation < gen && other.State == stateSigning {
			other.State = stateVerifyingOnly
		}
	}
	if gen > r.current {
		r.current = gen
	}
	return nil
}

// Sign issues a token with the highest usable generation.
func (r *KeyRingRollout) Sign(claims []byte) (string, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	best := -1
	for gen, ep := range r.epochs {
		if ep.State != statePublished && ep.State != stateSigning {
			continue
		}
		if gen > best {
			best = gen
		}
	}
	if best < 0 {
		return "", "", ErrNoSigningKey
	}

	ep := r.epochs[best]
	now := r.now()
	if ep.State == statePublished {
		ep.State = stateSigning
	}
	ep.LastSignedAt = now

	issuedNano := now.UnixNano()
	sig := base64.RawURLEncoding.EncodeToString(signatureBytes(ep.Kid, ep.PublicKey, claims, issuedNano))
	token := ep.Kid + "." + string(claims) + "." + sig
	return token, ep.Kid, nil
}

// Verify checks a token and returns its claims.
func (r *KeyRingRollout) Verify(token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidToken
	}
	kid, payload, sigPart := parts[0], parts[1], parts[2]
	if _, ok := parseKid(kid); !ok {
		return Claims{}, ErrInvalidToken
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	gen, ok := r.kids[kid]
	if !ok {
		return Claims{}, ErrUnknownKey
	}
	ep := r.epochs[gen]
	if ep == nil || ep.State == stateRetired || ep.State == stateStaged {
		return Claims{}, ErrUnknownKey
	}

	raw, err := base64.RawURLEncoding.DecodeString(sigPart)
	if err != nil || len(raw) != 8+sha256.Size {
		return Claims{}, ErrInvalidSignature
	}
	issuedNano := int64(binary.BigEndian.Uint64(raw[:8]))
	expected := signatureBytes(ep.Kid, ep.PublicKey, []byte(payload), issuedNano)
	if !hmac.Equal(expected[8:], raw[8:]) {
		return Claims{}, ErrInvalidSignature
	}

	issued := time.Unix(0, issuedNano)
	expires := issued.Add(TokenTTL)
	if !r.now().Before(expires) {
		return Claims{}, ErrTokenExpired
	}

	var decoded struct {
		Subject string `json:"subject"`
	}
	_ = json.Unmarshal([]byte(payload), &decoded)

	return Claims{
		Subject:    decoded.Subject,
		KeyID:      ep.Kid,
		Generation: ep.Generation,
		IssuedAt:   issued,
		ExpiresAt:  expires,
	}, nil
}

// Retire removes a generation once its tokens can no longer be valid.
func (r *KeyRingRollout) Retire(gen int, watermark time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	ep, exists := r.epochs[gen]
	if !exists {
		return ErrEpochNotFound
	}
	if ep.State == stateRetired {
		return nil
	}
	if ep.State == stateStaged {
		return ErrInvalidTransition
	}
	if watermark.Before(ep.LastSignedAt) {
		return ErrRetireTooEarly
	}

	now := r.now()
	if !now.After(ep.LastSignedAt.Add(TokenTTL + RetireGracePeriod)) {
		return ErrRetireTooEarly
	}

	ep.State = stateRetired
	r.retired[gen] = true
	return nil
}

// JWKS returns the currently published verification keys.
func (r *KeyRingRollout) JWKS() []JWK {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	gens := make([]int, 0, len(r.epochs))
	for gen := range r.epochs {
		gens = append(gens, gen)
	}
	sort.Ints(gens)

	out := make([]JWK, 0, len(gens))
	for _, gen := range gens {
		ep := r.epochs[gen]
		if !verificationActive(ep, now) {
			continue
		}
		out = append(out, JWK{
			Kty: "OKP",
			Use: "sig",
			Kid: ep.Kid,
			Alg: "Ed25519",
			N:   base64.RawURLEncoding.EncodeToString(ep.PublicKey),
		})
	}
	return out
}

// Snapshot captures the full ring state.
func (r *KeyRingRollout) Snapshot() (RingState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	gens := make([]int, 0, len(r.epochs))
	for gen := range r.epochs {
		gens = append(gens, gen)
	}
	sort.Ints(gens)

	state := RingState{
		Epochs:  make([]KeyRingEpoch, 0, len(gens)),
		Current: r.current,
	}
	for _, gen := range gens {
		state.Epochs = append(state.Epochs, cloneEpoch(r.epochs[gen]))
	}
	return state, nil
}

// Restore replaces the ring state with a previously captured snapshot.
func (r *KeyRingRollout) Restore(state RingState) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	newEpochs := make(map[int]*KeyRingEpoch, len(state.Epochs))
	newKids := make(map[string]int, len(state.Epochs))
	maxGen := 0
	maxPublished := 0
	for _, ep := range state.Epochs {
		if ep.Generation <= 0 {
			return ErrInvalidTransition
		}
		if _, dup := newEpochs[ep.Generation]; dup {
			return ErrInvalidTransition
		}
		if !validState(ep.State) {
			return ErrInvalidTransition
		}
		expectedKid := kidFor(ep.Generation, ep.PublicKey)
		if ep.Kid == "" {
			ep.Kid = expectedKid
		} else if ep.Kid != expectedKid {
			return ErrInvalidTransition
		}
		if ep.State == statePublished || ep.State == stateSigning || ep.State == stateVerifyingOnly || ep.State == stateRetired {
			if ep.Generation > maxPublished {
				maxPublished = ep.Generation
			}
		}

		cp := cloneEpochPtr(&ep)
		newEpochs[ep.Generation] = cp
		newKids[cp.Kid] = cp.Generation
		if ep.Generation > maxGen {
			maxGen = ep.Generation
		}
	}

	if maxGen == 0 {
		if state.Current != 0 {
			return ErrInvalidTransition
		}
	} else if state.Current != maxGen {
		return ErrInvalidTransition
	}

	now := r.now()
	active := 0
	for _, ep := range newEpochs {
		if verificationActive(ep, now) {
			active++
		}
	}
	if active > MaxPublishedKeys {
		return ErrKeyRingCapacity
	}

	for gen := range r.retired {
		ep, ok := newEpochs[gen]
		if !ok || ep.State != stateRetired {
			return ErrRetiredEpochRevive
		}
	}

	r.epochs = newEpochs
	r.kids = newKids
	r.current = maxGen
	r.maxPublished = maxPublished
	for gen, ep := range newEpochs {
		if ep.State == stateRetired {
			r.retired[gen] = true
		}
	}
	return nil
}

// CurrentGeneration returns the highest known generation, or zero.
func (r *KeyRingRollout) CurrentGeneration() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.current
}

// Status reports the lifecycle state of one generation.
func (r *KeyRingRollout) Status(gen int) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	ep, exists := r.epochs[gen]
	if !exists {
		return "", ErrEpochNotFound
	}
	return ep.State, nil
}
