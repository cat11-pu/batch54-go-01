package task

import (
	"errors"
	"sync"
)

const (
	// PageSize4K is the default page granularity of a dump plan.
	PageSize4K = int64(4096)
	// DefaultBudget is the default per-process dump budget in bytes.
	DefaultBudget = int64(1 << 20)
	// MaxDumpBytes is the hard upper bound of a per-process budget.
	MaxDumpBytes = int64(256 << 20)
	// MaxPendingPlans is the default number of pending plans.
	MaxPendingPlans = 64
	// MaxRegions is the number of VMA regions accepted by one Plan call.
	MaxRegions = 4096
	// MaxSensitiveRanges is the number of sensitive ranges accepted by Redact.
	MaxSensitiveRanges = 1024
)

// coredump_filter style selection bits.
const (
	FilterAnon   = 1 << 0
	FilterStack  = 1 << 1
	FilterHeap   = 1 << 2
	FilterFile   = 1 << 3
	FilterShared = 1 << 4
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidPID     = errors.New("invalid pid")
	ErrInvalidRegion  = errors.New("invalid memory region")
	ErrInvalidBudget  = errors.New("invalid dump budget")
	ErrDumpPending    = errors.New("dump already planned")
	ErrDumpInProgress = errors.New("dump in progress")
	ErrPlanTableFull  = errors.New("dump plan table full")
	ErrStalePlan      = errors.New("stale dump plan")
	ErrNoPlan         = errors.New("no pending dump plan")
	ErrBadSnapshot    = errors.New("malformed dump snapshot")
)

// VmaKind classifies one virtual memory area.
type VmaKind uint8

const (
	VmaAnon VmaKind = iota
	VmaStack
	VmaHeap
	VmaFile
)

// VmaRegion is one virtual memory area of the target process.
type VmaRegion struct {
	Start  uint64
	End    uint64
	Kind   VmaKind
	Shared bool
	ELF    bool
}

// Range is one sensitive byte range.
type Range struct {
	Start uint64
	End   uint64
}

// DumpPolicy configures page selection and volume limits.
type DumpPolicy struct {
	Filter        uint32
	PageSize      int64
	DefaultBudget int64
	MaxPlans      int
}

// PageRef is one page admitted into a dump plan.
type PageRef struct {
	Addr     uint64
	Region   int
	Forced   bool
	Redacted bool
}

// PlanState is the lifecycle state of a dump plan.
type PlanState uint8

const (
	PlanPending PlanState = iota
	PlanCommitted
	PlanAborted
)

// DumpPlan is the page list selected for one crashing process.
type DumpPlan struct {
	PID           int
	ID            uint64
	State         PlanState
	Pages         []PageRef
	Total         int64
	Budget        int64
	Forced        int
	Truncated     bool
	Redacted      int
	RedactedBytes int64
}

// DumpResult describes a committed dump.
type DumpResult struct {
	PID           int
	ID            uint64
	Pages         int
	Bytes         int64
	Forced        int
	Truncated     bool
	Redacted      int
	RedactedBytes int64
	Zeroed        []uint64
	Digest        string
}

// DumpStats is an aggregated counter snapshot.
type DumpStats struct {
	Plans         uint64
	Commits       uint64
	Aborts        uint64
	Bytes         int64
	RedactedPages uint64
	Truncated     uint64
	Restores      uint64
	Seq           uint64
}

// CoreDumpPlan guards dump planning, redaction and commit.
type CoreDumpPlan struct {
	state *dumpState
}

type dumpState struct {
	mu       sync.Mutex
	cfg      DumpPolicy
	pending  map[int]*DumpPlan
	budgets  map[int]int64
	inflight map[int]bool
	nextID   uint64
	seq      uint64
	plans    uint64
	commits  uint64
	aborts   uint64
	bytes    int64
	redacted uint64
	trunc    uint64
	restores uint64
}

// NewCoreDumpPlan builds an empty dump guard.
func NewCoreDumpPlan(cfg DumpPolicy) *CoreDumpPlan {
	return &CoreDumpPlan{state: &dumpState{cfg: cfg}}
}

// PageSize reports the effective page granularity.
func (g *CoreDumpPlan) PageSize() int64 { return 0 }

// Plan selects the pages of pid according to the configured filter.
func (g *CoreDumpPlan) Plan(pid int, regions []VmaRegion) (DumpPlan, error) {
	return DumpPlan{}, errNotImplemented
}

// Redact marks every planned page overlapping a sensitive range.
func (g *CoreDumpPlan) Redact(plan DumpPlan, sensitive []Range) error { return errNotImplemented }

// Commit finalizes a plan and reports what was written.
func (g *CoreDumpPlan) Commit(plan DumpPlan) (DumpResult, error) {
	return DumpResult{}, errNotImplemented
}

// Abort discards a pending plan.
func (g *CoreDumpPlan) Abort(plan DumpPlan) error { return errNotImplemented }

// SetBudget overrides the dump budget used by the next Plan of pid.
func (g *CoreDumpPlan) SetBudget(pid int, bytes int64) error { return errNotImplemented }

// GetPlan returns a copy of the pending plan of pid.
func (g *CoreDumpPlan) GetPlan(pid int) (DumpPlan, error) { return DumpPlan{}, errNotImplemented }

// Snapshot serializes the whole guard state.
func (g *CoreDumpPlan) Snapshot() ([]byte, error) { return nil, errNotImplemented }

// Restore replaces the guard state with a snapshot produced by Snapshot.
func (g *CoreDumpPlan) Restore(data []byte) error { return errNotImplemented }

// Stats returns the aggregated counters of the guard.
func (g *CoreDumpPlan) Stats() DumpStats { return DumpStats{} }
