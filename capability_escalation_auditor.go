package task

import (
	"encoding/json"
	"errors"
	"sort"
	"sync"
)

// Capability bit positions tracked by the auditor.
const (
	CapChown       = 0
	CapDACOverride = 1
	CapSetuid      = 7
	CapNetAdmin    = 12
	CapNetRaw      = 13
	CapSysPtrace   = 19
	CapSysAdmin    = 21

	// CapBits is the number of capability bits understood by the auditor.
	CapBits = 41

	// DefaultMaxProcs is the process table capacity used when the policy
	// leaves MaxProcs unset.
	DefaultMaxProcs = 64

	snapshotVersion = 1
)

const capabilityMask uint64 = (uint64(1) << CapBits) - 1

var (
	ErrInvalidPID             = errors.New("invalid pid")
	ErrUnknownPID             = errors.New("unknown pid")
	ErrTableFull              = errors.New("process table full")
	ErrBadSets                = errors.New("capability sets inconsistent")
	ErrAmbientOutsideBounding = errors.New("ambient outside bounding set")
	ErrBoundingRaise          = errors.New("bounding set cannot grow")
	ErrEscalation             = errors.New("capability escalation denied")
	ErrBadSnapshot            = errors.New("malformed capability snapshot")
)

// CapPolicy carries the audit policy applied to every load and exec check.
type CapPolicy struct {
	MaxProcs int    `json:"max_procs"`
	DenyMask uint64 `json:"deny_mask"`
}

// CapSets is one process desktop of capability sets.
type CapSets struct {
	Bounding    uint64 `json:"bounding"`
	Permitted   uint64 `json:"permitted"`
	Effective   uint64 `json:"effective"`
	Ambient     uint64 `json:"ambient"`
	Inheritable uint64 `json:"inheritable"`
	NoNewPrivs  bool   `json:"no_new_privs"`
}

// FileCaps describes the file capability xattrs of the exec target.
type FileCaps struct {
	Permitted   uint64
	Inheritable uint64
	Effective   bool
}

// CapStats is an aggregated counter snapshot of the chain.
type CapStats struct {
	Loads    uint64
	Execs    uint64
	Blocked  uint64
	Bounding uint64
	Restores uint64
	Seq      uint64
}

// CapabilityChain audits capability set transitions of tracked processes.
type CapabilityChain struct {
	pid   int
	sets  CapSets
	seq   uint64
	state *chainState
}

type chainState struct {
	mu       sync.Mutex
	cfg      CapPolicy
	procs    map[int]CapSets
	seq      uint64
	loads    uint64
	execs    uint64
	blocked  uint64
	bounding uint64
	restores uint64
}

type snapshotDocument struct {
	Version   int               `json:"version"`
	Policy    CapPolicy         `json:"policy"`
	Sequence  uint64            `json:"sequence"`
	Loads     uint64            `json:"loads"`
	Execs     uint64            `json:"execs"`
	Blocked   uint64            `json:"blocked"`
	Bounding  uint64            `json:"bounding"`
	Restores  uint64            `json:"restores"`
	Processes []snapshotProcess `json:"processes"`
}

type snapshotProcess struct {
	PID  int     `json:"pid"`
	Sets CapSets `json:"sets"`
}

// NewCapabilityChain builds an empty audit chain.
func NewCapabilityChain(cfg CapPolicy) *CapabilityChain {
	cfg.MaxProcs = effectiveCapacity(cfg.MaxProcs)
	return &CapabilityChain{state: &chainState{
		cfg:   cfg,
		procs: make(map[int]CapSets),
	}}
}

// Capacity reports the effective process table capacity.
func (c *CapabilityChain) Capacity() int {
	if c == nil || c.state == nil {
		return DefaultMaxProcs
	}
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	return c.state.cfg.MaxProcs
}

// Load registers or replaces the capability sets of pid.
func (c *CapabilityChain) Load(pid int, sets CapSets) (CapabilityChain, error) {
	if pid <= 0 {
		return CapabilityChain{}, ErrInvalidPID
	}
	if !validSets(sets) {
		return CapabilityChain{}, ErrBadSets
	}
	if sets.Ambient&^sets.Bounding != 0 {
		return CapabilityChain{}, ErrAmbientOutsideBounding
	}

	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	if _, ok := c.state.procs[pid]; !ok && len(c.state.procs) >= c.state.cfg.MaxProcs {
		return CapabilityChain{}, ErrTableFull
	}

	c.state.procs[pid] = sets
	c.state.loads++
	c.state.seq++
	return c.chainLocked(pid), nil
}

// Get returns the current chain snapshot of pid without mutating it.
func (c *CapabilityChain) Get(pid int) (CapabilityChain, error) {
	if pid <= 0 {
		return CapabilityChain{}, ErrInvalidPID
	}

	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	if _, ok := c.state.procs[pid]; !ok {
		return CapabilityChain{}, ErrUnknownPID
	}
	return c.chainLocked(pid), nil
}

// SetBounding shrinks the bounding set of pid.
func (c *CapabilityChain) SetBounding(pid int, mask uint64) error {
	if pid <= 0 {
		return ErrInvalidPID
	}

	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	sets, ok := c.state.procs[pid]
	if !ok {
		return ErrUnknownPID
	}
	if mask&^sets.Bounding != 0 {
		return ErrBoundingRaise
	}

	sets.Bounding = mask
	sets.Permitted &= mask
	sets.Effective &= mask
	sets.Ambient &= mask
	c.state.procs[pid] = sets
	c.state.bounding++
	c.state.seq++
	return nil
}

// SetAmbient replaces the ambient set of pid.
func (c *CapabilityChain) SetAmbient(pid int, mask uint64) error {
	if pid <= 0 {
		return ErrInvalidPID
	}

	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	sets, ok := c.state.procs[pid]
	if !ok {
		return ErrUnknownPID
	}
	if mask&^capabilityMask != 0 ||
		mask&^sets.Permitted != 0 ||
		mask&^sets.Inheritable != 0 {
		return ErrBadSets
	}
	if mask&^sets.Bounding != 0 {
		return ErrAmbientOutsideBounding
	}

	sets.Ambient = mask
	c.state.procs[pid] = sets
	c.state.seq++
	return nil
}

// ComputeExec computes the capability sets a process holds after exec.
func (c *CapabilityChain) ComputeExec(chain CapabilityChain, fileCaps FileCaps) (CapSets, error) {
	return computeExec(chain.sets, fileCaps), nil
}

// CheckExec is the guard invoked before exec of a file-caps target.
func (c *CapabilityChain) CheckExec(chain CapabilityChain, fileCaps FileCaps) error {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	c.state.execs++

	before := chain.sets
	after := computeExec(before, fileCaps)
	gained := (after.Permitted &^ before.Permitted) |
		(after.Effective &^ before.Effective) |
		(after.Ambient &^ before.Ambient)
	if gained&c.state.cfg.DenyMask != 0 {
		c.state.blocked++
		return ErrEscalation
	}
	return nil
}

// Snapshot serializes the whole audit chain.
func (c *CapabilityChain) Snapshot() ([]byte, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	pids := make([]int, 0, len(c.state.procs))
	for pid := range c.state.procs {
		pids = append(pids, pid)
	}
	sort.Ints(pids)

	processes := make([]snapshotProcess, 0, len(pids))
	for _, pid := range pids {
		processes = append(processes, snapshotProcess{
			PID:  pid,
			Sets: c.state.procs[pid],
		})
	}

	doc := snapshotDocument{
		Version:   snapshotVersion,
		Policy:    c.state.cfg,
		Sequence:  c.state.seq,
		Loads:     c.state.loads,
		Execs:     c.state.execs,
		Blocked:   c.state.blocked,
		Bounding:  c.state.bounding,
		Restores:  c.state.restores,
		Processes: processes,
	}
	return json.MarshalIndent(doc, "", "  ")
}

// Restore replaces the chain state with a snapshot produced by Snapshot.
func (c *CapabilityChain) Restore(data []byte) error {
	var doc snapshotDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return ErrBadSnapshot
	}
	if doc.Version != snapshotVersion || doc.Policy.MaxProcs < 0 {
		return ErrBadSnapshot
	}

	capacity := effectiveCapacity(doc.Policy.MaxProcs)
	if len(doc.Processes) > capacity {
		return ErrBadSnapshot
	}

	procs := make(map[int]CapSets, len(doc.Processes))
	for _, proc := range doc.Processes {
		if proc.PID <= 0 {
			return ErrBadSnapshot
		}
		if _, exists := procs[proc.PID]; exists {
			return ErrBadSnapshot
		}
		if !validSets(proc.Sets) ||
			proc.Sets.Ambient&^proc.Sets.Bounding != 0 {
			return ErrBadSnapshot
		}
		procs[proc.PID] = proc.Sets
	}

	doc.Policy.MaxProcs = capacity

	c.state.mu.Lock()
	defer c.state.mu.Unlock()

	c.state.cfg = doc.Policy
	c.state.procs = procs
	c.state.seq = doc.Sequence
	c.state.loads = doc.Loads
	c.state.execs = doc.Execs
	c.state.blocked = doc.Blocked
	c.state.bounding = doc.Bounding
	c.state.restores = doc.Restores + 1
	return nil
}

// Stats returns the aggregated counters of the chain.
func (c *CapabilityChain) Stats() CapStats {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	return CapStats{
		Loads:    c.state.loads,
		Execs:    c.state.execs,
		Blocked:  c.state.blocked,
		Bounding: c.state.bounding,
		Restores: c.state.restores,
		Seq:      c.state.seq,
	}
}

// PID reports the process id the chain snapshot belongs to.
func (ch CapabilityChain) PID() int { return ch.pid }

// Sets reports the capability sets captured by the chain snapshot.
func (ch CapabilityChain) Sets() CapSets { return ch.sets }

// Sequence reports the chain version the snapshot was taken at.
func (ch CapabilityChain) Sequence() uint64 { return ch.seq }

func (c *CapabilityChain) chainLocked(pid int) CapabilityChain {
	return CapabilityChain{
		pid:   pid,
		sets:  c.state.procs[pid],
		seq:   c.state.seq,
		state: c.state,
	}
}

func effectiveCapacity(maxProcs int) int {
	if maxProcs <= 0 {
		return DefaultMaxProcs
	}
	return maxProcs
}

func validSets(sets CapSets) bool {
	return sets.Bounding&^capabilityMask == 0 &&
		sets.Permitted&^capabilityMask == 0 &&
		sets.Effective&^capabilityMask == 0 &&
		sets.Ambient&^capabilityMask == 0 &&
		sets.Inheritable&^capabilityMask == 0 &&
		sets.Effective&^sets.Permitted == 0 &&
		sets.Ambient&^sets.Permitted == 0 &&
		sets.Ambient&^sets.Inheritable == 0
}

func computeExec(sets CapSets, fileCaps FileCaps) CapSets {
	bounding := sets.Bounding

	out := sets
	out.Permitted &= bounding
	out.Effective &= bounding
	out.Ambient &= bounding

	if sets.NoNewPrivs {
		return out
	}

	out.Permitted |= fileCaps.Permitted & bounding
	if fileCaps.Effective {
		out.Effective |= fileCaps.Permitted & bounding
	}

	out.Ambient &= out.Permitted
	return out
}
