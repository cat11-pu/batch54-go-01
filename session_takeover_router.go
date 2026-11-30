// Package task implements the session takeover router used after a gateway
// failure: epoch claims, epoch fences, ordered resend and persistent records.
package task

import (
	"errors"
	"sort"
	"sync"
)

// Errors reported by the takeover router.
var (
	ErrUnknownSession  = errors.New("unknown session")
	ErrBadClaim        = errors.New("claim fields are invalid")
	ErrStaleEpoch      = errors.New("epoch is stale")
	ErrFutureEpoch     = errors.New("epoch is from the future")
	ErrPendingFull     = errors.New("pending window is full")
	ErrSessionReleased = errors.New("session is released")
	ErrBadEnvelope     = errors.New("envelope payload is empty")
	ErrBadRecord       = errors.New("session record is invalid")
)

// SessionID identifies one player session.
type SessionID string

// GatewayID identifies one gateway process.
type GatewayID string

// Envelope is one server message waiting for client acknowledgement.
type Envelope struct {
	Session SessionID
	Seq     uint64
	Payload string
}

// SessionState is the read-only view of one session.
type SessionState struct {
	Session  SessionID
	Epoch    uint64
	Gateway  GatewayID
	Acked    uint64
	Pending  int
	Released bool
}

// ClaimResult reports one accepted session claim.
type ClaimResult struct {
	Session SessionID
	Epoch   uint64
	Gateway GatewayID
	Created bool
}

// SessionRecord is one persistent takeover record.
type SessionRecord struct {
	Session   SessionID
	Epoch     uint64
	Gateway   GatewayID
	Acked     uint64
	Released  bool
	Envelopes []Envelope
}

// RouterConfig configures the takeover router.
type RouterConfig struct {
	MaxPending int
}

type sessionEntry struct {
	epoch     uint64
	gateway   GatewayID
	released  bool
	nextSeq   uint64
	acked     uint64
	envelopes []Envelope
}

// EpochClaim routes session takeovers across gateways.
type EpochClaim struct {
	mu       sync.Mutex
	cfg      RouterConfig
	sessions map[SessionID]*sessionEntry
	tokens   map[string]ClaimResult
}

// NewEpochClaim builds an empty takeover router.
func NewEpochClaim(cfg RouterConfig) *EpochClaim {
	return &EpochClaim{
		cfg:      cfg,
		sessions: make(map[SessionID]*sessionEntry),
		tokens:   make(map[string]ClaimResult),
	}
}

// Claim takes a session over on one gateway with a one-time token.
func (e *EpochClaim) Claim(sessionID, gatewayID, token string) (ClaimResult, error) {
	if sessionID == "" || gatewayID == "" || token == "" {
		return ClaimResult{}, ErrBadClaim
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if res, ok := e.tokens[token]; ok {
		return res, nil
	}

	session := SessionID(sessionID)
	gateway := GatewayID(gatewayID)
	entry, exists := e.sessions[session]
	if exists && entry.released {
		return ClaimResult{}, ErrSessionReleased
	}

	result := ClaimResult{
		Session: session,
		Gateway: gateway,
		Created: !exists,
	}
	if !exists {
		entry = &sessionEntry{
			epoch:   1,
			gateway: gateway,
			nextSeq: 1,
		}
		e.sessions[session] = entry
	} else {
		entry.epoch++
		entry.gateway = gateway
	}

	result.Epoch = entry.epoch
	e.tokens[token] = result
	return result, nil
}

// Fence validates that a writer is using the current epoch.
func (e *EpochClaim) Fence(sessionID string, epoch uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.sessions[SessionID(sessionID)]
	if !ok {
		return ErrUnknownSession
	}
	if entry.released {
		return ErrSessionReleased
	}
	if epoch < entry.epoch {
		return ErrStaleEpoch
	}
	if epoch > entry.epoch {
		return ErrFutureEpoch
	}
	return nil
}

// Push queues one server message for the session.
func (e *EpochClaim) Push(sessionID string, payload string) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.sessions[SessionID(sessionID)]
	if !ok {
		return 0, ErrUnknownSession
	}
	if entry.released {
		return 0, ErrSessionReleased
	}
	if payload == "" {
		return 0, ErrBadEnvelope
	}
	if len(entry.envelopes) >= e.cfg.MaxPending {
		return 0, ErrPendingFull
	}

	seq := entry.nextSeq
	entry.nextSeq++
	entry.envelopes = append(entry.envelopes, Envelope{
		Session: SessionID(sessionID),
		Seq:     seq,
		Payload: payload,
	})
	return seq, nil
}

// Ack marks one queued message as delivered.
func (e *EpochClaim) Ack(sessionID string, seq uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.sessions[SessionID(sessionID)]
	if !ok {
		return ErrUnknownSession
	}
	if entry.released {
		return ErrSessionReleased
	}

	for i, envelope := range entry.envelopes {
		if envelope.Seq != seq {
			continue
		}
		copy(entry.envelopes[i:], entry.envelopes[i+1:])
		entry.envelopes[len(entry.envelopes)-1] = Envelope{}
		entry.envelopes = entry.envelopes[:len(entry.envelopes)-1]
		break
	}

	for entry.acked+1 < entry.nextSeq && !hasPending(entry.envelopes, entry.acked+1) {
		entry.acked++
	}
	return nil
}

// Pending returns up to limit unacknowledged messages in seq order.
func (e *EpochClaim) Pending(sessionID string, limit int) ([]Envelope, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.sessions[SessionID(sessionID)]
	if !ok {
		return nil, ErrUnknownSession
	}
	if limit <= 0 {
		return []Envelope{}, nil
	}

	n := len(entry.envelopes)
	if limit < n {
		n = limit
	}
	out := make([]Envelope, n)
	copy(out, entry.envelopes[:n])
	return out, nil
}

// Release ends one session and drops its pending window.
func (e *EpochClaim) Release(sessionID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.sessions[SessionID(sessionID)]
	if !ok {
		return ErrUnknownSession
	}
	entry.released = true
	entry.envelopes = nil
	return nil
}

// State returns a snapshot of one session.
func (e *EpochClaim) State(sessionID string) (SessionState, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.sessions[SessionID(sessionID)]
	if !ok {
		return SessionState{}, ErrUnknownSession
	}
	return SessionState{
		Session:  SessionID(sessionID),
		Epoch:    entry.epoch,
		Gateway:  entry.gateway,
		Acked:    entry.acked,
		Pending:  len(entry.envelopes),
		Released: entry.released,
	}, nil
}

// Epoch reports the current epoch of one session.
func (e *EpochClaim) Epoch(sessionID string) (uint64, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	entry, ok := e.sessions[SessionID(sessionID)]
	if !ok {
		return 0, false
	}
	return entry.epoch, true
}

// Sessions lists the known session ids in ascending order.
func (e *EpochClaim) Sessions() []SessionID {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := make([]SessionID, 0, len(e.sessions))
	for session := range e.sessions {
		out = append(out, session)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Snapshot returns the persistent records of all sessions.
func (e *EpochClaim) Snapshot() []SessionRecord {
	e.mu.Lock()
	defer e.mu.Unlock()

	sessions := make([]SessionID, 0, len(e.sessions))
	for session := range e.sessions {
		sessions = append(sessions, session)
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i] < sessions[j] })

	out := make([]SessionRecord, 0, len(sessions))
	for _, session := range sessions {
		entry := e.sessions[session]
		out = append(out, SessionRecord{
			Session:   session,
			Epoch:     entry.epoch,
			Gateway:   entry.gateway,
			Acked:     entry.acked,
			Released:  entry.released,
			Envelopes: cloneEnvelopes(entry.envelopes),
		})
	}
	return out
}

// Restore rebuilds the router from persistent records.
func (e *EpochClaim) Restore(records []SessionRecord) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	sessions := make(map[SessionID]*sessionEntry, len(records))
	for _, record := range records {
		if record.Session == "" || record.Epoch == 0 {
			return ErrBadRecord
		}
		if _, ok := sessions[record.Session]; ok {
			return ErrBadRecord
		}

		seen := make(map[uint64]struct{}, len(record.Envelopes))
		envelopes := make([]Envelope, len(record.Envelopes))
		for i, envelope := range record.Envelopes {
			if envelope.Seq == 0 {
				return ErrBadRecord
			}
			if _, ok := seen[envelope.Seq]; ok {
				return ErrBadRecord
			}
			seen[envelope.Seq] = struct{}{}
			envelopes[i] = Envelope{
				Session: record.Session,
				Seq:     envelope.Seq,
				Payload: envelope.Payload,
			}
		}
		sort.Slice(envelopes, func(i, j int) bool { return envelopes[i].Seq < envelopes[j].Seq })

		nextSeq := record.Acked + 1
		if len(envelopes) > 0 && envelopes[len(envelopes)-1].Seq >= nextSeq {
			nextSeq = envelopes[len(envelopes)-1].Seq + 1
		}
		if nextSeq == 0 {
			return ErrBadRecord
		}

		sessions[record.Session] = &sessionEntry{
			epoch:     record.Epoch,
			gateway:   record.Gateway,
			released:  record.Released,
			nextSeq:   nextSeq,
			acked:     record.Acked,
			envelopes: envelopes,
		}
	}

	e.sessions = sessions
	e.tokens = make(map[string]ClaimResult)
	return nil
}

func hasPending(envelopes []Envelope, seq uint64) bool {
	for _, envelope := range envelopes {
		if envelope.Seq == seq {
			return true
		}
	}
	return false
}

func cloneEnvelopes(envelopes []Envelope) []Envelope {
	if len(envelopes) == 0 {
		return nil
	}
	out := make([]Envelope, len(envelopes))
	copy(out, envelopes)
	return out
}
