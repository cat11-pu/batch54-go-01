// Package task implements local verification of certificate transparency
// log proofs: inclusion paths, consistency proofs and signed tree heads.
package task

import (
	"errors"
)

// errNotImplemented marks behaviour that is still missing.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the verifier.
var (
	ErrBadProof     = errors.New("proof is not usable")
	ErrBadHead      = errors.New("signed tree head is not usable")
	ErrBadKey       = errors.New("log key is not an ed25519 public key")
	ErrKeyTableFull = errors.New("log key table is full")
	ErrUnknownLog   = errors.New("unknown log")
	ErrBadSignature = errors.New("tree head signature is not valid")
)

// AuditPath is one inclusion proof submitted for verification.
type AuditPath struct {
	LeafIndex uint64
	TreeSize  uint64
	Hashes    [][]byte
	Root      []byte
}

// SignedHead is one signed tree head published by a log.
type SignedHead struct {
	LogID     string
	TreeSize  uint64
	RootHash  []byte
	Timestamp int64
}

// VerifierConfig bounds the log key table and the verified head cache.
type VerifierConfig struct {
	MaxLogKeys int
	MaxHeads   int
}

// VerifierStats reports the size of the verifier tables.
type VerifierStats struct {
	LogKeys       int
	Heads         int
	Verifications uint64
	Rejections    uint64
}

// Verifier checks inclusion proofs, consistency proofs and signed heads.
type Verifier struct {
	cfg VerifierConfig
}

// NewVerifier builds an empty verifier with the given limits.
func NewVerifier(cfg VerifierConfig) *Verifier {
	return &Verifier{cfg: cfg}
}

// LeafHash computes the RFC 6962 leaf hash of one log entry.
func (v *Verifier) LeafHash(entry []byte) []byte {
	return nil
}

// NodeHash computes the RFC 6962 inner node hash of two child hashes.
func (v *Verifier) NodeHash(left, right []byte) []byte {
	return nil
}

// Root computes the Merkle tree hash of the given leaves in order.
func (v *Verifier) Root(leaves [][]byte) []byte {
	return nil
}

// VerifyInclusion checks one leaf against a tree root and its audit path.
func (v *Verifier) VerifyInclusion(leafIndex, treeSize uint64, leaf []byte, path [][]byte, root []byte) error {
	return errNotImplemented
}

// VerifyConsistency checks that a newer tree head extends an older one.
func (v *Verifier) VerifyConsistency(oldSize, newSize uint64, oldRoot, newRoot []byte, proof [][]byte) error {
	return errNotImplemented
}

// CheckPath verifies a prepared inclusion proof record.
func (v *Verifier) CheckPath(a AuditPath, leaf []byte) error {
	return errNotImplemented
}

// SetLogKey registers the ed25519 public key of one log.
func (v *Verifier) SetLogKey(logID string, key []byte) error {
	return errNotImplemented
}

// VerifySTH checks the signature of one signed tree head.
func (v *Verifier) VerifySTH(sth SignedHead, sig []byte) error {
	return errNotImplemented
}

// CacheHead stores one verified tree head for later comparison.
func (v *Verifier) CacheHead(logID string, sth SignedHead) error {
	return errNotImplemented
}

// KnownHead returns the cached head of one log.
func (v *Verifier) KnownHead(logID string) (SignedHead, bool) {
	return SignedHead{}, false
}

// LogKeys lists the registered log ids, sorted.
func (v *Verifier) LogKeys() []string {
	return nil
}

// DropLogKey removes one registered log key.
func (v *Verifier) DropLogKey(logID string) int {
	return 0
}

// Stats returns the size of the verifier tables and the verification counters.
func (v *Verifier) Stats() VerifierStats {
	return VerifierStats{}
}
