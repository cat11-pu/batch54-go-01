package task

import (
	"errors"
	"sync"
	"time"
)

// JobState is the lifecycle state of one transfer job.
type JobState string

const (
	JobApplied   JobState = "applied"
	JobFrozen    JobState = "frozen"
	JobCarried   JobState = "carried"
	JobCommitted JobState = "committed"
	JobAborted   JobState = "aborted"

	AssetKindItem       = "item"
	AssetKindGold       = "gold"
	AssetKindMail       = "mail"
	AssetKindRealmBound = "realm_bound"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidPlayer  = errors.New("invalid player id")
	ErrInvalidRealm   = errors.New("invalid realm id")
	ErrSameRealm      = errors.New("source and target realm are identical")
	ErrCooldown       = errors.New("transfer cooldown active")
	ErrRealmFull      = errors.New("target realm at capacity")
	ErrJobNotFound    = errors.New("transfer job not found")
	ErrBadState       = errors.New("job state does not allow this operation")
	ErrInvalidAsset   = errors.New("invalid asset reference")
	ErrDuplicateAsset = errors.New("duplicate asset reference")
	ErrAssetLimit     = errors.New("asset limit exceeded")
	ErrInvalidTicket  = errors.New("invalid target ticket")
	ErrTicketUsed     = errors.New("target ticket already used")
)

// AssetRef is one asset carried by a transfer job.
type AssetRef struct {
	Kind  string
	ID    string
	Bytes int64
}

// CarryResult reports how many assets entered the transfer package.
type CarryResult struct {
	Carried int
	Skipped int
	Bytes   int64
}

// TransferConfig holds the admission rules of the guard.
type TransferConfig struct {
	Cooldown       time.Duration
	TargetCapacity int
	MaxAssets      int
	MaxBytes       int64
}

// TransferJob is the public record of one cross-realm transfer.
type TransferJob struct {
	ID        string
	PlayerID  string
	FromRealm string
	ToRealm   string
	State     JobState
	Assets    []AssetRef
	Ticket    string
	Reason    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TransferState is the full snapshot of the guard.
type TransferState struct {
	Jobs        []TransferJob
	UsedTickets []string
	LastCommit  map[string]time.Time
	Residents   map[string]int
	Frozen      map[string]bool
	Seq         int
}

// TransferGuard orchestrates jobs from a source realm to a target realm.
type TransferGuard struct {
	mu        sync.Mutex
	cfg       TransferConfig
	clock     func() time.Time
	jobs      map[string]*TransferJob
	used      map[string]bool
	last      map[string]time.Time
	residents map[string]int
	frozen    map[string]bool
	seq       int
}

// NewTransferGuard builds a guard with the given admission rules.
func NewTransferGuard(cfg TransferConfig, clock func() time.Time) *TransferGuard {
	if clock == nil {
		clock = time.Now
	}
	return &TransferGuard{
		cfg:       cfg,
		clock:     clock,
		jobs:      make(map[string]*TransferJob),
		used:      make(map[string]bool),
		last:      make(map[string]time.Time),
		residents: make(map[string]int),
		frozen:    make(map[string]bool),
	}
}

// Apply validates eligibility and creates a transfer job.
func (g *TransferGuard) Apply(playerID, fromRealm, toRealm string) (TransferJob, error) {
	return TransferJob{}, errNotImplemented
}

// Freeze makes the source character read-only and locks the job package.
func (g *TransferGuard) Freeze(jobID string) error { return errNotImplemented }

// Carry validates and loads assets into the transfer package.
func (g *TransferGuard) Carry(jobID string, assets []AssetRef) (CarryResult, error) {
	return CarryResult{}, errNotImplemented
}

// Commit lands the character on the target realm with a one-time ticket.
func (g *TransferGuard) Commit(jobID, targetTicket string) error { return errNotImplemented }

// Abort cancels a job and releases the source character.
func (g *TransferGuard) Abort(jobID, reason string) error { return errNotImplemented }

// Status returns the lifecycle state of a job.
func (g *TransferGuard) Status(jobID string) (JobState, error) { return "", errNotImplemented }

// Assets lists the assets accepted into the transfer package.
func (g *TransferGuard) Assets(jobID string) ([]AssetRef, error) { return nil, errNotImplemented }

// SourceWritable reports whether the player may still write on the source realm.
func (g *TransferGuard) SourceWritable(playerID string) bool { return false }

// Transfer returns the public record of a job.
func (g *TransferGuard) Transfer(jobID string) (TransferJob, error) {
	return TransferJob{}, errNotImplemented
}

// Snapshot returns a deep copy of the guard state.
func (g *TransferGuard) Snapshot() TransferState { return TransferState{} }

// Restore replaces the guard state with a snapshot.
func (g *TransferGuard) Restore(state TransferState) error { return errNotImplemented }
