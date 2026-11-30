package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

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
func (n Node) Depth() int { return 0 }

// FreezeState 是节点或子树的冻结状态。
type FreezeState int

const (
	StateThawed FreezeState = iota
	StateFreezing
	StatePartial
	StateFrozen
)

// String 返回状态名称。
func (s FreezeState) String() string { return "" }

// FreezeStatus 是一次状态查询的结果。
type FreezeStatus struct {
	Path   string
	State  FreezeState
	Frozen []string
	Total  int
}

// Converged 报告整棵子树是否全部冻结。
func (s FreezeStatus) Converged() bool { return false }

// CycleID 是冻结周期的编号。
type CycleID uint64

// FreezeCycle 编排整棵 cgroup 子树的冻结与解冻。
type FreezeCycle struct {
	ctrl Controller
}

// NewFreezeCycle 创建编排器。
func NewFreezeCycle(c Controller) *FreezeCycle { return &FreezeCycle{ctrl: c} }

// Enumerate 按父先子后的顺序列出子树节点。
func (c *FreezeCycle) Enumerate(root string) ([]Node, error) { return nil, errNotImplemented }

// Freeze 冻结整棵子树并返回周期编号。
func (c *FreezeCycle) Freeze(path string) (CycleID, error) { return 0, errNotImplemented }

// Status 重新读取节点事件并返回子树状态。
func (c *FreezeCycle) Status(path string) (FreezeStatus, error) {
	return FreezeStatus{}, errNotImplemented
}

// AwaitConverged 等待周期内全部节点冻结。
func (c *FreezeCycle) AwaitConverged(id CycleID, d time.Duration) error {
	return errNotImplemented
}

// Thaw 解冻整棵子树并确认节点事件归零。
func (c *FreezeCycle) Thaw(path string) error { return errNotImplemented }

// Abort 解冻本周期写过的全部节点。
func (c *FreezeCycle) Abort(id CycleID) error { return errNotImplemented }

// Cycles 返回仍然有效的周期编号。
func (c *FreezeCycle) Cycles() []CycleID { return nil }

// Nodes 返回某周期写过的节点路径，按升序排列。
func (c *FreezeCycle) Nodes(id CycleID) []string { return nil }
