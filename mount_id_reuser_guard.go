package task

import (
	"errors"
	"io"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrParseLine 表示一行 mountinfo 无法解析。
	ErrParseLine = errors.New("malformed mountinfo line")
	// ErrUnknownMount 表示挂载 ID 不存在。
	ErrUnknownMount = errors.New("unknown mount id")
	// ErrStaleMount 表示挂载引用已经失效。
	ErrStaleMount = errors.New("stale mount reference")
	// ErrBindMismatch 表示绑定关系两端身份不一致。
	ErrBindMismatch = errors.New("bind identity mismatch")
	// ErrTableFull 表示挂载表超过容量上限。
	ErrTableFull = errors.New("mount table full")
)

// MaxMounts 是单张挂载表的容量上限。
const MaxMounts = 8192

// MountRef 是一个挂载身份快照。
type MountRef struct {
	ID         uint32
	ParentID   uint32
	Major      uint32
	Minor      uint32
	Root       string
	Mountpoint string
	FSType     string
	Gen        uint64
}

// Delta 描述一次刷新的表差异。
type Delta struct {
	Gen     uint64
	Added   []uint32
	Removed []uint32
	Reused  []uint32
}

// MountGuard 维护 mount ID 到挂载身份的代际映射。
type MountGuard struct{}

// NewMountGuard 创建一张空的挂载身份表。
func NewMountGuard() *MountGuard { return &MountGuard{} }

// Refresh 解析一份 mountinfo 并原子替换当前表。
func (g *MountGuard) Refresh(r io.Reader) (Delta, error) { return Delta{}, errNotImplemented }

// Resolve 按挂载 ID 查询挂载身份。
func (g *MountGuard) Resolve(id uint32) (MountRef, bool) { return MountRef{}, false }

// Lookup 按挂载点查询挂载身份。
func (g *MountGuard) Lookup(path string) (MountRef, bool) { return MountRef{}, false }

// Guard 复核某个挂载 ID 的当前身份是否仍与 expect 一致。
func (g *MountGuard) Guard(id uint32, expect MountRef) error { return errNotImplemented }

// Bind 把 mountID 登记为 parentID 的绑定实例。
func (g *MountGuard) Bind(mountID, parentID uint32) error { return errNotImplemented }

// Generation 返回全局刷新代际。
func (g *MountGuard) Generation() uint64 { return 0 }

// Forget 删除一个挂载条目并返回此前是否存在。
func (g *MountGuard) Forget(id uint32) bool { return false }

// Len 返回当前条目数。
func (g *MountGuard) Len() int { return 0 }

// Snapshot 返回按 ID 升序的挂载身份副本。
func (g *MountGuard) Snapshot() []MountRef { return nil }
