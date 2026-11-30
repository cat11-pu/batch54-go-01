package task

import "errors"

// errNotImplemented marks operations whose real behaviour still has to be
// provided by the module under construction.
var errNotImplemented = errors.New("not implemented")

var (
	ErrBadAlg            = errors.New("hash algorithm unsupported or duplicated")
	ErrBadPCR            = errors.New("pcr index not configured")
	ErrTooManyPCRs       = errors.New("too many pcrs")
	ErrTooManyBanks      = errors.New("too many banks")
	ErrExtendTooLong     = errors.New("extend input exceeds bank digest size")
	ErrBankNotConfigured = errors.New("bank not configured")
	ErrLocalityDenied    = errors.New("locality not permitted for pcr reset")
	ErrBadStateLen       = errors.New("state digest length mismatch")
	ErrMixedAlgs         = errors.New("replay mixes hash algorithms on one pcr")
	ErrBadSelection      = errors.New("quote selection invalid")
)

// HashAlg names one digest bank of the platform configuration registers.
type HashAlg uint8

const (
	HashSHA1   HashAlg = 1
	HashSHA256 HashAlg = 2
	HashSHA384 HashAlg = 3
	HashSHA512 HashAlg = 4
)

// PcrEvent is one entry of the append-only extension log.
type PcrEvent struct {
	PCR  uint32
	Alg  HashAlg
	Data []byte
}

// PcrState is the digest of one (pcr, bank) pair.
type PcrState struct {
	PCR   uint32
	Alg   HashAlg
	Value []byte
}

// Selection names the pcr and bank set covered by a quote.
type Selection struct {
	PCRs []uint32
	Algs []HashAlg
}

// QuoteInfo is the outcome of a quote request.
type QuoteInfo struct {
	Digest []byte
	Nonce  []byte
	PCRs   []PcrState
}

// PcrBank holds the digest accumulators of a set of pcr/bank pairs together
// with the event log needed to replay them.
type PcrBank struct{}

// NewBank configures the bank set and the measured pcr indexes.
func NewBank(algs []HashAlg, pcrs []uint32) (*PcrBank, error) {
	return &PcrBank{}, nil
}

// Extend folds d into the accumulator of (pcr, alg).
func (b *PcrBank) Extend(pcr uint32, alg HashAlg, d []byte) error {
	return errNotImplemented
}

// Read returns a copy of the current digest of (pcr, alg).
func (b *PcrBank) Read(pcr uint32, alg HashAlg) ([]byte, error) {
	return nil, errNotImplemented
}

// ResetLocality resets pcr when the caller's locality is allowed to do so.
func (b *PcrBank) ResetLocality(pcr uint32, locality uint8) error {
	return errNotImplemented
}

// Replay rebuilds digests from an event list without touching live state.
func (b *PcrBank) Replay(evts []PcrEvent) (map[uint32][]byte, error) {
	return nil, errNotImplemented
}

// Quote signs the selected pcr digests together with nonce.
func (b *PcrBank) Quote(sel Selection, nonce []byte) (QuoteInfo, error) {
	return QuoteInfo{}, errNotImplemented
}

// Snapshot returns a stable copy of every configured (pcr, bank) digest.
func (b *PcrBank) Snapshot() []PcrState {
	return nil
}

// Restore replaces all digests from states after validating them as a whole.
func (b *PcrBank) Restore(states []PcrState) error {
	return errNotImplemented
}

// EventLog returns a copy of the extension log in append order.
func (b *PcrBank) EventLog() []PcrEvent {
	return nil
}

// PCRCount reports how many pcr indexes are configured.
func (b *PcrBank) PCRCount() int {
	return 0
}

// BankCount reports how many hash banks are configured.
func (b *PcrBank) BankCount() int {
	return 0
}
