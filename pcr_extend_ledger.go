package task

import (
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"sort"
	"sync"
)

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
type PcrBank struct {
	mu     sync.RWMutex
	algs   []HashAlg
	pcrs   []uint32
	algSet map[HashAlg]bool
	pcrSet map[uint32]bool
	values map[uint32]map[HashAlg][]byte
	events []PcrEvent
}

func digestSize(alg HashAlg) (int, bool) {
	switch alg {
	case HashSHA1:
		return sha1.Size, true
	case HashSHA256:
		return sha256.Size, true
	case HashSHA384:
		return sha512.Size384, true
	case HashSHA512:
		return sha512.Size, true
	default:
		return 0, false
	}
}

func digest(alg HashAlg, data []byte) []byte {
	switch alg {
	case HashSHA1:
		sum := sha1.Sum(data)
		return sum[:]
	case HashSHA256:
		sum := sha256.Sum256(data)
		return sum[:]
	case HashSHA384:
		sum := sha512.Sum384(data)
		return sum[:]
	case HashSHA512:
		sum := sha512.Sum512(data)
		return sum[:]
	default:
		return nil
	}
}

func cloneBytes(src []byte) []byte {
	if src == nil {
		return nil
	}
	dst := make([]byte, len(src))
	copy(dst, src)
	return dst
}

// NewBank configures the bank set and the measured pcr indexes.
func NewBank(algs []HashAlg, pcrs []uint32) (*PcrBank, error) {
	if len(algs) == 0 {
		return nil, ErrBadAlg
	}

	seenAlgs := make(map[HashAlg]bool, len(algs))
	for _, alg := range algs {
		if _, ok := digestSize(alg); !ok {
			return nil, ErrBadAlg
		}
		if seenAlgs[alg] {
			return nil, ErrBadAlg
		}
		seenAlgs[alg] = true
	}
	if len(algs) > 3 {
		return nil, ErrTooManyBanks
	}

	if len(pcrs) > 24 {
		return nil, ErrTooManyPCRs
	}
	seenPCRs := make(map[uint32]bool, len(pcrs))
	for _, pcr := range pcrs {
		if pcr >= 24 {
			return nil, ErrBadPCR
		}
		if seenPCRs[pcr] {
			return nil, ErrBadPCR
		}
		seenPCRs[pcr] = true
	}

	b := &PcrBank{
		algSet: make(map[HashAlg]bool, len(algs)),
		pcrSet: make(map[uint32]bool, len(pcrs)),
		values: make(map[uint32]map[HashAlg][]byte, len(pcrs)),
	}

	for _, alg := range []HashAlg{HashSHA1, HashSHA256, HashSHA384, HashSHA512} {
		if seenAlgs[alg] {
			b.algs = append(b.algs, alg)
			b.algSet[alg] = true
		}
	}

	b.pcrs = append([]uint32(nil), pcrs...)
	sort.Slice(b.pcrs, func(i, j int) bool { return b.pcrs[i] < b.pcrs[j] })

	for _, pcr := range b.pcrs {
		b.pcrSet[pcr] = true
		bankValues := make(map[HashAlg][]byte, len(b.algs))
		for _, alg := range b.algs {
			size, _ := digestSize(alg)
			bankValues[alg] = make([]byte, size)
		}
		b.values[pcr] = bankValues
	}

	return b, nil
}

// Extend folds d into the accumulator of (pcr, alg).
func (b *PcrBank) Extend(pcr uint32, alg HashAlg, d []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.pcrSet[pcr] {
		return ErrBadPCR
	}
	if !b.algSet[alg] {
		return ErrBankNotConfigured
	}
	size, _ := digestSize(alg)
	if len(d) > size {
		return ErrExtendTooLong
	}

	old := b.values[pcr][alg]
	buf := make([]byte, len(old)+len(d))
	copy(buf, old)
	copy(buf[len(old):], d)
	b.values[pcr][alg] = digest(alg, buf)
	b.events = append(b.events, PcrEvent{PCR: pcr, Alg: alg, Data: cloneBytes(d)})
	return nil
}

// Read returns a copy of the current digest of (pcr, alg).
func (b *PcrBank) Read(pcr uint32, alg HashAlg) ([]byte, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if !b.pcrSet[pcr] {
		return nil, ErrBadPCR
	}
	if !b.algSet[alg] {
		return nil, ErrBankNotConfigured
	}
	return cloneBytes(b.values[pcr][alg]), nil
}

// ResetLocality resets pcr when the caller's locality is allowed to do so.
func (b *PcrBank) ResetLocality(pcr uint32, locality uint8) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.pcrSet[pcr] {
		return ErrBadPCR
	}

	allowed := locality == 4
	if pcr >= 16 {
		allowed = locality == 4 || locality == 5
	}
	if !allowed {
		return ErrLocalityDenied
	}

	for _, alg := range b.algs {
		size, _ := digestSize(alg)
		b.values[pcr][alg] = make([]byte, size)
	}

	kept := make([]PcrEvent, 0, len(b.events))
	for _, ev := range b.events {
		if ev.PCR != pcr {
			kept = append(kept, ev)
		}
	}
	b.events = kept
	return nil
}

// Replay rebuilds digests from an event list without touching live state.
func (b *PcrBank) Replay(evts []PcrEvent) (map[uint32][]byte, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	result := make(map[uint32][]byte)
	eventAlg := make(map[uint32]HashAlg)

	for _, ev := range evts {
		if !b.pcrSet[ev.PCR] {
			return nil, ErrBadPCR
		}
		if !b.algSet[ev.Alg] {
			return nil, ErrBankNotConfigured
		}
		size, _ := digestSize(ev.Alg)
		if len(ev.Data) > size {
			return nil, ErrExtendTooLong
		}

		if prev, ok := eventAlg[ev.PCR]; ok {
			if prev != ev.Alg {
				return nil, ErrMixedAlgs
			}
		} else {
			eventAlg[ev.PCR] = ev.Alg
			result[ev.PCR] = make([]byte, size)
		}

		old := result[ev.PCR]
		buf := make([]byte, len(old)+len(ev.Data))
		copy(buf, old)
		copy(buf[len(old):], ev.Data)
		result[ev.PCR] = digest(ev.Alg, buf)
	}

	return result, nil
}

// Quote signs the selected pcr digests together with nonce.
func (b *PcrBank) Quote(sel Selection, nonce []byte) (QuoteInfo, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if len(sel.PCRs) == 0 || len(sel.Algs) == 0 {
		return QuoteInfo{}, ErrBadSelection
	}

	selectedPCRs := make(map[uint32]bool, len(sel.PCRs))
	for _, pcr := range sel.PCRs {
		if !b.pcrSet[pcr] {
			return QuoteInfo{}, ErrBadSelection
		}
		selectedPCRs[pcr] = true
	}
	selectedAlgs := make(map[HashAlg]bool, len(sel.Algs))
	for _, alg := range sel.Algs {
		if !b.algSet[alg] {
			return QuoteInfo{}, ErrBadSelection
		}
		selectedAlgs[alg] = true
	}

	pcrs := make([]uint32, 0, len(selectedPCRs))
	for pcr := range selectedPCRs {
		pcrs = append(pcrs, pcr)
	}
	sort.Slice(pcrs, func(i, j int) bool { return pcrs[i] < pcrs[j] })

	algs := make([]HashAlg, 0, len(selectedAlgs))
	for _, alg := range []HashAlg{HashSHA1, HashSHA256, HashSHA384, HashSHA512} {
		if selectedAlgs[alg] {
			algs = append(algs, alg)
		}
	}

	body := make([]byte, 0, len(nonce))
	body = append(body, nonce...)
	states := make([]PcrState, 0, len(pcrs)*len(algs))
	for _, pcr := range pcrs {
		for _, alg := range algs {
			value := b.values[pcr][alg]
			body = append(body, value...)
			states = append(states, PcrState{PCR: pcr, Alg: alg, Value: cloneBytes(value)})
		}
	}
	sum := sha256.Sum256(body)

	return QuoteInfo{
		Digest: sum[:],
		Nonce:  cloneBytes(nonce),
		PCRs:   states,
	}, nil
}

// Snapshot returns a stable copy of every configured (pcr, bank) digest.
func (b *PcrBank) Snapshot() []PcrState {
	b.mu.RLock()
	defer b.mu.RUnlock()

	states := make([]PcrState, 0, len(b.pcrs)*len(b.algs))
	for _, pcr := range b.pcrs {
		for _, alg := range b.algs {
			states = append(states, PcrState{
				PCR:   pcr,
				Alg:   alg,
				Value: cloneBytes(b.values[pcr][alg]),
			})
		}
	}
	return states
}

// Restore replaces all digests from states after validating them as a whole.
func (b *PcrBank) Restore(states []PcrState) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, st := range states {
		if !b.pcrSet[st.PCR] || !b.algSet[st.Alg] {
			return ErrBadStateLen
		}
		size, _ := digestSize(st.Alg)
		if len(st.Value) != size {
			return ErrBadStateLen
		}
	}

	for _, st := range states {
		b.values[st.PCR][st.Alg] = cloneBytes(st.Value)
	}
	return nil
}

// EventLog returns a copy of the extension log in append order.
func (b *PcrBank) EventLog() []PcrEvent {
	b.mu.RLock()
	defer b.mu.RUnlock()

	evts := make([]PcrEvent, len(b.events))
	for i, ev := range b.events {
		evts[i] = PcrEvent{PCR: ev.PCR, Alg: ev.Alg, Data: cloneBytes(ev.Data)}
	}
	return evts
}

// PCRCount reports how many pcr indexes are configured.
func (b *PcrBank) PCRCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.pcrs)
}

// BankCount reports how many hash banks are configured.
func (b *PcrBank) BankCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.algs)
}
