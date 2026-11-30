package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	// ErrBadLine 表示 io.max 行无法解析。
	ErrBadLine = errors.New("malformed io.max line")
	// ErrBadDevice 表示设备主次号不合法。
	ErrBadDevice = errors.New("malformed device id")
	// ErrBadOp 表示未知的读写方向。
	ErrBadOp = errors.New("unknown io operation")
	// ErrInvalidCgroup 表示 cgroup 名为空。
	ErrInvalidCgroup = errors.New("invalid cgroup")
	// ErrQuotaExceeded 表示本次扣减会超出任一维限额。
	ErrQuotaExceeded = errors.New("io quota exceeded")
	// ErrNoDevice 表示设备未在该 cgroup 上登记。
	ErrNoDevice = errors.New("device not configured")
	// ErrNoCgroup 表示 cgroup 未登记。
	ErrNoCgroup = errors.New("cgroup not configured")
	// ErrTooManyDevices 表示单 cgroup 设备数超过上限。
	ErrTooManyDevices = errors.New("too many devices in cgroup")
)

// Unlimited 表示该维度不限量。
const Unlimited uint64 = ^uint64(0)

// MaxDevicesPerCgroup 是单个 cgroup 的设备数上限。
const MaxDevicesPerCgroup = 4096

// Op 是读写方向。
type Op uint8

const (
	// OpRead 表示读方向。
	OpRead Op = iota
	// OpWrite 表示写方向。
	OpWrite
)

// String 返回读写方向文本。
func (o Op) String() string { return "" }

// Device 是块设备主次号。
type Device struct {
	Major uint32
	Minor uint32
}

// String 返回主:次形式的文本。
func (d Device) String() string { return "" }

// IoBudget 描述单个设备的四维限额，Unlimited 表示不限。
type IoBudget struct {
	Device    Device
	ReadBPS   uint64
	WriteBPS  uint64
	ReadIOPS  uint64
	WriteIOPS uint64
}

// DeviceBudget 是快照中的单设备视图。
type DeviceBudget struct {
	Device Device
	Limit  IoBudget
	Used   IoBudget
}

// Quota 保存各 cgroup 的设备限额与当前窗口用量。
type Quota struct{}

// NewQuota 创建一张空的配额表。
func NewQuota() *Quota { return &Quota{} }

// ParseLimit 解析一行 io.max 配置。
func ParseLimit(line string) (IoBudget, error) { return IoBudget{}, errNotImplemented }

// Apply 把一份设备限额登记到 cgroup。
func (q *Quota) Apply(cg string, b IoBudget) error { return errNotImplemented }

// Charge 在限额内扣减一次设备用量。
func (q *Quota) Charge(cg string, dev Device, op Op, nbytes, iops uint64) error {
	return errNotImplemented
}

// Remaining 返回 cgroup 下各设备的剩余额度副本。
func (q *Quota) Remaining(cg string) map[Device]IoBudget { return nil }

// Reset 清零 cgroup 下全部设备的窗口用量。
func (q *Quota) Reset(cg string) error { return errNotImplemented }

// Snapshot 返回按主次号升序的设备限额与用量。
func (q *Quota) Snapshot(cg string) ([]DeviceBudget, error) { return nil, errNotImplemented }

// Devices 返回 cgroup 下按主次号升序的设备列表。
func (q *Quota) Devices(cg string) []Device { return nil }
