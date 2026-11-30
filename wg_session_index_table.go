package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidIndex   = errors.New("invalid index")
	ErrIndexInUse     = errors.New("index in use")
	ErrIndexExhausted = errors.New("index exhausted")
	ErrUnknownIndex   = errors.New("unknown index")
	ErrEpochExists    = errors.New("epoch exists")
	ErrUnknownEpoch   = errors.New("unknown epoch")
	ErrStaleEpoch     = errors.New("stale epoch")
	ErrInvalidState   = errors.New("invalid state")
)

// KeypairSlot is one installed keypair generation.
type KeypairSlot struct {
	LocalIndex  uint32
	RemoteIndex uint32
	Epoch       uint64
	InstalledAt time.Time
	Messages    uint64
}

// TableConfig holds index capacity and rekey thresholds.
type TableConfig struct {
	MaxIndexes         int
	RekeyAfterMessages uint64
	RekeyAfter         time.Duration
}

// TableStats is a point-in-time snapshot of the index table.
type TableStats struct {
	Allocated    int
	Free         int
	Slots        int
	CurrentEpoch uint64
}

// TableState is the serializable form of a Table.
type TableState struct {
	Slots       []KeypairSlot
	UsedIndexes []uint32
	FreeIndexes []uint32
	Current     uint64
	Previous    uint64
	Next        uint64
}

// Table owns local session indexes and three keypair generations.
type Table struct {
	cfg TableConfig
}

// NewTable builds a Table with the supplied configuration.
func NewTable(cfg TableConfig) *Table {
	return &Table{cfg: cfg}
}

// AllocLocalIndex reserves a fresh local index.
func (t *Table) AllocLocalIndex() (uint32, error) {
	return 0, errNotImplemented
}

// InstallPair registers a keypair slot for one epoch.
func (t *Table) InstallPair(local, remote uint32, epoch uint64, now time.Time) error {
	return errNotImplemented
}

// Promote makes epoch the current sending generation.
func (t *Table) Promote(epoch uint64) error {
	return errNotImplemented
}

// ResolveRecv finds the slot that should receive on index.
func (t *Table) ResolveRecv(index uint32) (*KeypairSlot, bool) {
	return nil, false
}

// SendSlot returns the current sending slot.
func (t *Table) SendSlot() (*KeypairSlot, bool) {
	return nil, false
}

// NeedsRekey reports whether epoch should start a new handshake.
func (t *Table) NeedsRekey(epoch uint64, now time.Time) bool {
	return false
}

// RetireBefore removes slots older than epoch and reports the count.
func (t *Table) RetireBefore(epoch uint64) int {
	return 0
}

// ReleaseLocalIndex marks a local index as free.
func (t *Table) ReleaseLocalIndex(index uint32) error {
	return errNotImplemented
}

// CurrentEpoch reports the current sending generation.
func (t *Table) CurrentEpoch() uint64 {
	return 0
}

// Stats returns a snapshot of the table counters.
func (t *Table) Stats() TableStats {
	return TableStats{}
}

// Snapshot returns a serializable copy of the table state.
func (t *Table) Snapshot() (TableState, error) {
	return TableState{}, errNotImplemented
}

// Restore replaces the table state with a snapshot.
func (t *Table) Restore(state TableState) error {
	return errNotImplemented
}
