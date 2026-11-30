package task

import (
	"errors"
	"sort"
	"strconv"
	"strings"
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
	g.mu.Lock()
	defer g.mu.Unlock()

	if strings.TrimSpace(playerID) == "" {
		return TransferJob{}, ErrInvalidPlayer
	}
	if strings.TrimSpace(fromRealm) == "" || strings.TrimSpace(toRealm) == "" {
		return TransferJob{}, ErrInvalidRealm
	}
	if fromRealm == toRealm {
		return TransferJob{}, ErrSameRealm
	}

	now := g.clock()
	if g.cfg.Cooldown > 0 {
		if committedAt, ok := g.last[playerID]; ok && now.Before(committedAt.Add(g.cfg.Cooldown)) {
			return TransferJob{}, ErrCooldown
		}
	}
	if g.cfg.TargetCapacity > 0 &&
		g.residents[toRealm]+g.inFlightLocked(toRealm) >= g.cfg.TargetCapacity {
		return TransferJob{}, ErrRealmFull
	}

	g.seq++
	job := &TransferJob{
		ID:        "job-" + strconv.Itoa(g.seq),
		PlayerID:  playerID,
		FromRealm: fromRealm,
		ToRealm:   toRealm,
		State:     JobApplied,
		CreatedAt: now,
		UpdatedAt: now,
	}
	g.jobs[job.ID] = job
	return cloneJob(job), nil
}

// Freeze makes the source character read-only and locks the job package.
func (g *TransferGuard) Freeze(jobID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	job, ok := g.jobs[jobID]
	if !ok {
		return ErrJobNotFound
	}
	if job.State != JobApplied {
		return ErrBadState
	}

	job.State = JobFrozen
	job.UpdatedAt = g.clock()
	g.frozen[job.PlayerID] = true
	return nil
}

// Carry validates and loads assets into the transfer package.
func (g *TransferGuard) Carry(jobID string, assets []AssetRef) (CarryResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	job, ok := g.jobs[jobID]
	if !ok {
		return CarryResult{}, ErrJobNotFound
	}
	if job.State != JobFrozen {
		return CarryResult{}, ErrBadState
	}

	seen := make(map[string]struct{}, len(assets))
	for _, asset := range assets {
		if asset.ID == "" {
			return CarryResult{}, ErrInvalidAsset
		}
		if _, duplicate := seen[asset.ID]; duplicate {
			return CarryResult{}, ErrDuplicateAsset
		}
		seen[asset.ID] = struct{}{}
	}

	carried := make([]AssetRef, 0, len(assets))
	var result CarryResult
	var totalBytes int64
	for _, asset := range assets {
		if !isTransferableAsset(asset.Kind) {
			result.Skipped++
			continue
		}
		if asset.Bytes < 0 {
			return CarryResult{}, ErrInvalidAsset
		}
		if g.cfg.MaxAssets > 0 && len(carried)+1 > g.cfg.MaxAssets {
			return CarryResult{}, ErrAssetLimit
		}
		if asset.Bytes > maxInt64-totalBytes ||
			(g.cfg.MaxBytes > 0 && asset.Bytes > g.cfg.MaxBytes-totalBytes) {
			return CarryResult{}, ErrAssetLimit
		}

		carried = append(carried, asset)
		totalBytes += asset.Bytes
	}

	job.Assets = cloneAssets(carried)
	job.State = JobCarried
	job.UpdatedAt = g.clock()

	result.Carried = len(carried)
	result.Bytes = totalBytes
	return result, nil
}

// Commit lands the character on the target realm with a one-time ticket.
func (g *TransferGuard) Commit(jobID, targetTicket string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	job, ok := g.jobs[jobID]
	if !ok {
		return ErrJobNotFound
	}
	if strings.TrimSpace(targetTicket) == "" {
		return ErrInvalidTicket
	}
	if g.used[targetTicket] {
		return ErrTicketUsed
	}
	if job.State != JobCarried {
		return ErrBadState
	}
	if err := g.validatePackageLocked(job.Assets); err != nil {
		return err
	}
	if g.cfg.TargetCapacity > 0 && g.residents[job.ToRealm]+1 > g.cfg.TargetCapacity {
		return ErrRealmFull
	}

	now := g.clock()
	job.State = JobCommitted
	job.Ticket = targetTicket
	job.UpdatedAt = now
	g.used[targetTicket] = true
	g.last[job.PlayerID] = now
	g.residents[job.ToRealm]++
	g.syncFrozenLocked(job.PlayerID)
	return nil
}

// Abort cancels a job and releases the source character.
func (g *TransferGuard) Abort(jobID, reason string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	job, ok := g.jobs[jobID]
	if !ok {
		return ErrJobNotFound
	}
	switch job.State {
	case JobApplied, JobFrozen, JobCarried:
	default:
		return ErrBadState
	}

	job.State = JobAborted
	job.Reason = reason
	job.UpdatedAt = g.clock()
	g.syncFrozenLocked(job.PlayerID)
	return nil
}

// Status returns the lifecycle state of a job.
func (g *TransferGuard) Status(jobID string) (JobState, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	job, ok := g.jobs[jobID]
	if !ok {
		return "", ErrJobNotFound
	}
	return job.State, nil
}

// Assets lists the assets accepted into the transfer package.
func (g *TransferGuard) Assets(jobID string) ([]AssetRef, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	job, ok := g.jobs[jobID]
	if !ok {
		return nil, ErrJobNotFound
	}
	return cloneAssets(job.Assets), nil
}

// SourceWritable reports whether the player may still write on the source realm.
func (g *TransferGuard) SourceWritable(playerID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.frozen[playerID] {
		return false
	}
	for _, job := range g.jobs {
		if job.PlayerID == playerID && job.State == JobFrozen {
			return false
		}
	}
	return true
}

// Transfer returns the public record of a job.
func (g *TransferGuard) Transfer(jobID string) (TransferJob, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	job, ok := g.jobs[jobID]
	if !ok {
		return TransferJob{}, ErrJobNotFound
	}
	return cloneJob(job), nil
}

// Snapshot returns a deep copy of the guard state.
func (g *TransferGuard) Snapshot() TransferState {
	g.mu.Lock()
	defer g.mu.Unlock()

	jobs := make([]TransferJob, 0, len(g.jobs))
	for _, job := range g.jobs {
		jobs = append(jobs, cloneJob(job))
	}
	sort.Slice(jobs, func(i, j int) bool {
		return jobNumber(jobs[i].ID) < jobNumber(jobs[j].ID)
	})

	tickets := make([]string, 0, len(g.used))
	for ticket, isUsed := range g.used {
		if isUsed {
			tickets = append(tickets, ticket)
		}
	}
	sort.Strings(tickets)

	lastCommit := make(map[string]time.Time, len(g.last))
	for playerID, committedAt := range g.last {
		lastCommit[playerID] = committedAt
	}
	residents := make(map[string]int, len(g.residents))
	for realm, count := range g.residents {
		residents[realm] = count
	}
	frozen := make(map[string]bool, len(g.frozen))
	for playerID, isFrozen := range g.frozen {
		frozen[playerID] = isFrozen
	}

	return TransferState{
		Jobs:        jobs,
		UsedTickets: tickets,
		LastCommit:  lastCommit,
		Residents:   residents,
		Frozen:      frozen,
		Seq:         g.seq,
	}
}

// Restore replaces the guard state with a snapshot.
func (g *TransferGuard) Restore(state TransferState) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	jobs := make(map[string]*TransferJob, len(state.Jobs))
	seq := state.Seq
	for i := range state.Jobs {
		job := cloneJob(&state.Jobs[i])
		jobs[job.ID] = &job
		if n := jobNumber(job.ID); n > seq {
			seq = n
		}
	}

	used := make(map[string]bool, len(state.UsedTickets))
	for _, ticket := range state.UsedTickets {
		if ticket != "" {
			used[ticket] = true
		}
	}
	for _, job := range jobs {
		if job.State == JobCommitted && job.Ticket != "" {
			used[job.Ticket] = true
		}
	}

	lastCommit := make(map[string]time.Time, len(state.LastCommit))
	for playerID, committedAt := range state.LastCommit {
		lastCommit[playerID] = committedAt
	}
	residents := make(map[string]int, len(state.Residents))
	for realm, count := range state.Residents {
		residents[realm] = count
	}

	frozen := make(map[string]bool, len(state.Frozen))
	for playerID, isFrozen := range state.Frozen {
		frozen[playerID] = isFrozen
	}
	if state.Frozen == nil {
		for _, job := range jobs {
			if job.State == JobFrozen {
				frozen[job.PlayerID] = true
			}
		}
	}

	g.jobs = jobs
	g.used = used
	g.last = lastCommit
	g.residents = residents
	g.frozen = frozen
	g.seq = seq
	return nil
}

const maxInt64 = int64(^uint64(0) >> 1)

func (g *TransferGuard) inFlightLocked(realm string) int {
	count := 0
	for _, job := range g.jobs {
		if job.ToRealm != realm {
			continue
		}
		switch job.State {
		case JobApplied, JobFrozen, JobCarried:
			count++
		}
	}
	return count
}

func (g *TransferGuard) validatePackageLocked(assets []AssetRef) error {
	if g.cfg.MaxAssets > 0 && len(assets) > g.cfg.MaxAssets {
		return ErrAssetLimit
	}

	seen := make(map[string]struct{}, len(assets))
	var totalBytes int64
	for _, asset := range assets {
		if asset.ID == "" || asset.Bytes < 0 || !isTransferableAsset(asset.Kind) {
			return ErrInvalidAsset
		}
		if _, duplicate := seen[asset.ID]; duplicate {
			return ErrDuplicateAsset
		}
		seen[asset.ID] = struct{}{}
		if asset.Bytes > maxInt64-totalBytes ||
			(g.cfg.MaxBytes > 0 && asset.Bytes > g.cfg.MaxBytes-totalBytes) {
			return ErrAssetLimit
		}
		totalBytes += asset.Bytes
	}
	return nil
}

func (g *TransferGuard) syncFrozenLocked(playerID string) {
	for _, job := range g.jobs {
		if job.PlayerID == playerID && job.State == JobFrozen {
			g.frozen[playerID] = true
			return
		}
	}
	delete(g.frozen, playerID)
}

func isTransferableAsset(kind string) bool {
	switch kind {
	case AssetKindItem, AssetKindGold, AssetKindMail:
		return true
	default:
		return false
	}
}

func jobNumber(jobID string) int {
	if !strings.HasPrefix(jobID, "job-") {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(jobID, "job-"))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func cloneJob(job *TransferJob) TransferJob {
	clone := *job
	clone.Assets = cloneAssets(job.Assets)
	return clone
}

func cloneAssets(assets []AssetRef) []AssetRef {
	if assets == nil {
		return nil
	}
	clone := make([]AssetRef, len(assets))
	copy(clone, assets)
	return clone
}
