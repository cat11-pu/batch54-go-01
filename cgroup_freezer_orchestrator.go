package task

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrPartialFreeze = errors.New("partial freeze")
	ErrStillFrozen   = errors.New("still frozen")
	ErrUnknownCycle  = errors.New("unknown cycle")
	ErrNoSuchNode    = errors.New("no such node")
	ErrInvalidPath   = errors.New("invalid path")
)

// Controller 抽象 cgroup 文件系统的读写。
type Controller interface {
	List(path string) ([]string, error)
	Write(path, value string) error
	Read(path string) (string, error)
}

// Node 是冻结子树中的一个节点。
type Node struct {
	Path   string
	Parent string
	Level  int
}

// Depth 返回节点在子树中的层级，根为 0。
func (n Node) Depth() int { return n.Level }

// FreezeState 是节点或子树的冻结状态。
type FreezeState int

const (
	StateThawed FreezeState = iota
	StateFreezing
	StatePartial
	StateFrozen
)

// String 返回状态名称。
func (s FreezeState) String() string {
	switch s {
	case StateThawed:
		return "thawed"
	case StateFreezing:
		return "freezing"
	case StatePartial:
		return "partial"
	case StateFrozen:
		return "frozen"
	default:
		return "unknown"
	}
}

// FreezeStatus 是一次状态查询的结果。
type FreezeStatus struct {
	Path   string
	State  FreezeState
	Frozen []string
	Total  int
}

// Converged 报告整棵子树是否全部冻结。
func (s FreezeStatus) Converged() bool {
	return s.Total > 0 && s.State == StateFrozen && len(s.Frozen) == s.Total
}

// CycleID 是冻结周期的编号。
type CycleID uint64

// FreezeCycle 编排整棵 cgroup 子树的冻结与解冻。
type FreezeCycle struct {
	ctrl Controller

	ctrlMu sync.Mutex

	mu     sync.Mutex
	nextID CycleID
	cycles map[CycleID]*cycleState
	gates  map[string]*pathGate
}

type cycleState struct {
	path      string
	nodes     []string
	thawOrder []string
	active    bool
}

type pathGate struct {
	mu      sync.Mutex
	waiters int
}

// NewFreezeCycle 创建编排器。
func NewFreezeCycle(c Controller) *FreezeCycle {
	return &FreezeCycle{
		ctrl:   c,
		cycles: make(map[CycleID]*cycleState),
		gates:  make(map[string]*pathGate),
	}
}

// Enumerate 按父先子后的顺序列出子树节点。
func (c *FreezeCycle) Enumerate(root string) ([]Node, error) {
	pre, _, err := c.walk(root)
	if err != nil {
		return nil, err
	}
	return pre, nil
}

// Freeze 冻结整棵子树并返回周期编号。
func (c *FreezeCycle) Freeze(path string) (CycleID, error) {
	if strings.TrimSpace(path) == "" {
		return 0, ErrInvalidPath
	}

	unlock := c.lockPath(path)
	defer unlock()

	pre, post, err := c.walk(path)
	if err != nil {
		return 0, err
	}

	written := make(map[string]bool, len(pre))
	for _, node := range pre {
		if err := c.write(node.Path, "1"); err != nil {
			c.rollback(post, written)
			return 0, err
		}
		written[node.Path] = true
	}

	nodes := make([]string, 0, len(pre))
	for _, node := range pre {
		nodes = append(nodes, node.Path)
	}
	thawOrder := make([]string, 0, len(post))
	for _, node := range post {
		thawOrder = append(thawOrder, node.Path)
	}

	c.mu.Lock()
	c.ensureStateMapsLocked()
	c.nextID++
	id := c.nextID
	c.cycles[id] = &cycleState{
		path:      path,
		nodes:     nodes,
		thawOrder: thawOrder,
		active:    true,
	}
	c.mu.Unlock()

	return id, nil
}

// Status 重新读取节点事件并返回子树状态。
func (c *FreezeCycle) Status(path string) (FreezeStatus, error) {
	unlock := c.lockPath(path)
	defer unlock()

	pre, _, err := c.walk(path)
	if err != nil {
		return FreezeStatus{}, err
	}

	nodes := make([]string, 0, len(pre))
	for _, node := range pre {
		nodes = append(nodes, node.Path)
	}
	return c.statusOf(path, nodes)
}

// AwaitConverged 等待周期内全部节点冻结。
func (c *FreezeCycle) AwaitConverged(id CycleID, d time.Duration) error {
	cycle := c.activeCycle(id)
	if cycle == nil {
		return ErrUnknownCycle
	}

	deadline := time.Now().Add(d)
	const pollInterval = 5 * time.Millisecond

	for {
		if c.activeCycle(id) == nil {
			return ErrUnknownCycle
		}

		status, err := c.statusOf(cycle.path, cycle.nodes)
		if err != nil {
			return err
		}
		if status.Converged() {
			return nil
		}

		now := time.Now()
		if !now.Before(deadline) {
			return ErrPartialFreeze
		}

		wait := deadline.Sub(now)
		if wait > pollInterval {
			wait = pollInterval
		}
		time.Sleep(wait)
	}
}

// Thaw 解冻整棵子树并确认节点事件归零。
func (c *FreezeCycle) Thaw(path string) error {
	unlock := c.lockPath(path)
	defer unlock()

	_, post, err := c.walk(path)
	if err != nil {
		return err
	}

	if err := c.writeAllThawed(post); err != nil {
		return err
	}

	for _, node := range post {
		frozen, err := c.readFrozen(node.Path)
		if err != nil {
			return err
		}
		if frozen {
			return ErrStillFrozen
		}
	}

	c.deactivateCyclesWithin(path)
	return nil
}

// Abort 解冻本周期写过的全部节点。
func (c *FreezeCycle) Abort(id CycleID) error {
	cycle := c.activeCycle(id)
	if cycle == nil {
		return ErrUnknownCycle
	}

	unlock := c.lockPath(cycle.path)
	defer unlock()

	if c.activeCycle(id) == nil {
		return ErrUnknownCycle
	}

	if err := c.writeThawed(cycle.thawOrder); err != nil {
		return err
	}

	for _, path := range cycle.thawOrder {
		frozen, err := c.readFrozen(path)
		if err != nil {
			return err
		}
		if frozen {
			return ErrStillFrozen
		}
	}

	c.mu.Lock()
	if current := c.cycles[id]; current == cycle {
		current.active = false
	}
	c.mu.Unlock()

	return nil
}

// Cycles 返回仍然有效的周期编号。
func (c *FreezeCycle) Cycles() []CycleID {
	c.mu.Lock()
	defer c.mu.Unlock()

	ids := make([]CycleID, 0, len(c.cycles))
	for id, cycle := range c.cycles {
		if cycle.active {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// Nodes 返回某周期写过的节点路径，按升序排列。
func (c *FreezeCycle) Nodes(id CycleID) []string {
	c.mu.Lock()
	cycle := c.cycles[id]
	if cycle == nil {
		c.mu.Unlock()
		return nil
	}
	nodes := append([]string(nil), cycle.nodes...)
	c.mu.Unlock()

	sort.Strings(nodes)
	return nodes
}

func (c *FreezeCycle) walk(root string) ([]Node, []Node, error) {
	pre := make([]Node, 0)
	post := make([]Node, 0)
	seen := map[string]bool{root: true}

	var visit func(path, parent string, level int) error
	visit = func(path, parent string, level int) error {
		children, err := c.list(path)
		if err != nil {
			if path == root {
				return ErrNoSuchNode
			}
			return err
		}

		node := Node{Path: path, Parent: parent, Level: level}
		pre = append(pre, node)

		for _, child := range children {
			if seen[child] {
				continue
			}
			seen[child] = true
			if err := visit(child, path, level+1); err != nil {
				return err
			}
		}

		post = append(post, node)
		return nil
	}

	if err := visit(root, "", 0); err != nil {
		return nil, nil, err
	}
	return pre, post, nil
}

func (c *FreezeCycle) statusOf(path string, nodes []string) (FreezeStatus, error) {
	status := FreezeStatus{
		Path:  path,
		Total: len(nodes),
	}

	for _, node := range nodes {
		frozen, err := c.readFrozen(node)
		if err != nil {
			return FreezeStatus{}, err
		}
		if frozen {
			status.Frozen = append(status.Frozen, node)
		}
	}

	switch {
	case status.Total == 0:
		status.State = StateThawed
	case len(status.Frozen) == status.Total:
		status.State = StateFrozen
	case len(status.Frozen) == 0:
		status.State = StateThawed
	default:
		status.State = StatePartial
	}

	return status, nil
}

func (c *FreezeCycle) rollback(post []Node, written map[string]bool) {
	for _, node := range post {
		if !written[node.Path] {
			continue
		}
		_ = c.write(node.Path, "0")
	}
}

func (c *FreezeCycle) writeAllThawed(post []Node) error {
	paths := make([]string, 0, len(post))
	for _, node := range post {
		paths = append(paths, node.Path)
	}
	return c.writeThawed(paths)
}

func (c *FreezeCycle) writeThawed(paths []string) error {
	var firstErr error
	for _, path := range paths {
		if err := c.write(path, "0"); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (c *FreezeCycle) readFrozen(path string) (bool, error) {
	raw, err := c.read(path)
	if err != nil {
		return false, err
	}
	return parseFrozen(raw)
}

func parseFrozen(raw string) (bool, error) {
	fields := strings.Fields(raw)
	for i := 0; i < len(fields); i++ {
		field := strings.TrimSuffix(fields[i], ":")

		if strings.HasPrefix(field, "frozen=") {
			return parseFrozenValue(strings.TrimPrefix(field, "frozen="), raw)
		}
		if field == "frozen" && i+1 < len(fields) {
			return parseFrozenValue(fields[i+1], raw)
		}
	}

	if len(fields) == 1 {
		return parseFrozenValue(fields[0], raw)
	}
	return false, fmt.Errorf("malformed events value %q", raw)
}

func parseFrozenValue(value, raw string) (bool, error) {
	switch value {
	case "0":
		return false, nil
	case "1":
		return true, nil
	default:
		return false, fmt.Errorf("malformed events value %q", raw)
	}
}

func (c *FreezeCycle) activeCycle(id CycleID) *cycleState {
	c.mu.Lock()
	defer c.mu.Unlock()

	cycle := c.cycles[id]
	if cycle == nil || !cycle.active {
		return nil
	}
	return cycle
}

func (c *FreezeCycle) deactivateCyclesWithin(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, cycle := range c.cycles {
		if pathWithin(cycle.path, path) {
			cycle.active = false
		}
	}
}

func pathWithin(path, root string) bool {
	if path == root {
		return true
	}

	root = strings.TrimRight(root, "/")
	if root == "" {
		return strings.HasPrefix(path, "/")
	}
	return strings.HasPrefix(path, root+"/")
}

func (c *FreezeCycle) ensureStateMapsLocked() {
	if c.cycles == nil {
		c.cycles = make(map[CycleID]*cycleState)
	}
	if c.gates == nil {
		c.gates = make(map[string]*pathGate)
	}
}

func (c *FreezeCycle) lockPath(path string) func() {
	c.mu.Lock()
	c.ensureStateMapsLocked()
	gate := c.gates[path]
	if gate == nil {
		gate = &pathGate{}
		c.gates[path] = gate
	}
	gate.waiters++
	c.mu.Unlock()

	gate.mu.Lock()
	return func() {
		gate.mu.Unlock()

		c.mu.Lock()
		gate.waiters--
		if gate.waiters == 0 {
			delete(c.gates, path)
		}
		c.mu.Unlock()
	}
}

func (c *FreezeCycle) list(path string) ([]string, error) {
	c.ctrlMu.Lock()
	defer c.ctrlMu.Unlock()

	children, err := c.ctrl.List(path)
	if err != nil {
		return nil, err
	}
	return append([]string(nil), children...), nil
}

func (c *FreezeCycle) write(path, value string) error {
	c.ctrlMu.Lock()
	defer c.ctrlMu.Unlock()
	return c.ctrl.Write(path, value)
}

func (c *FreezeCycle) read(path string) (string, error) {
	c.ctrlMu.Lock()
	defer c.ctrlMu.Unlock()
	return c.ctrl.Read(path)
}
