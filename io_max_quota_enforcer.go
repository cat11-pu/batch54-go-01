package task

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var (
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
func (o Op) String() string {
	switch o {
	case OpRead:
		return "read"
	case OpWrite:
		return "write"
	default:
		return "unknown"
	}
}

// Device 是块设备主次号。
type Device struct {
	Major uint32
	Minor uint32
}

// String 返回主:次形式的文本。
func (d Device) String() string {
	return strconv.FormatUint(uint64(d.Major), 10) + ":" + strconv.FormatUint(uint64(d.Minor), 10)
}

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

type deviceState struct {
	limit IoBudget
	used  IoBudget
}

// Quota 保存各 cgroup 的设备限额与当前窗口用量。
type Quota struct {
	mu      sync.Mutex
	cgroups map[string]map[Device]*deviceState
}

// NewQuota 创建一张空的配额表。
func NewQuota() *Quota {
	return &Quota{cgroups: make(map[string]map[Device]*deviceState)}
}

// ParseLimit 解析一行 io.max 配置。
func ParseLimit(line string) (IoBudget, error) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return IoBudget{}, ErrBadLine
	}

	dev, ok := parseDevice(fields[0])
	if !ok {
		return IoBudget{}, ErrBadLine
	}

	budget := IoBudget{
		Device:    dev,
		ReadBPS:   Unlimited,
		WriteBPS:  Unlimited,
		ReadIOPS:  Unlimited,
		WriteIOPS: Unlimited,
	}

	for _, field := range fields[1:] {
		key, value, found := strings.Cut(field, "=")
		if !found || key == "" || value == "" {
			return IoBudget{}, ErrBadLine
		}

		limit := Unlimited
		if value != "max" {
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return IoBudget{}, ErrBadLine
			}
			limit = n
		}

		switch key {
		case "rbps":
			budget.ReadBPS = limit
		case "wbps":
			budget.WriteBPS = limit
		case "riops":
			budget.ReadIOPS = limit
		case "wiops":
			budget.WriteIOPS = limit
		default:
			return IoBudget{}, ErrBadLine
		}
	}

	return budget, nil
}

func parseDevice(raw string) (Device, bool) {
	if strings.Count(raw, ":") != 1 {
		return Device{}, false
	}
	majorText, minorText, _ := strings.Cut(raw, ":")
	if majorText == "" || minorText == "" {
		return Device{}, false
	}
	major, err := strconv.ParseUint(majorText, 10, 32)
	if err != nil {
		return Device{}, false
	}
	minor, err := strconv.ParseUint(minorText, 10, 32)
	if err != nil {
		return Device{}, false
	}
	return Device{Major: uint32(major), Minor: uint32(minor)}, true
}

// Apply 把一份设备限额登记到 cgroup。
func (q *Quota) Apply(cg string, b IoBudget) error {
	if cg == "" {
		return ErrInvalidCgroup
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.cgroups == nil {
		q.cgroups = make(map[string]map[Device]*deviceState)
	}
	devices, exists := q.cgroups[cg]
	if !exists {
		devices = make(map[Device]*deviceState)
		q.cgroups[cg] = devices
	}

	state, exists := devices[b.Device]
	if !exists {
		if len(devices) >= MaxDevicesPerCgroup {
			return ErrTooManyDevices
		}
		state = &deviceState{}
		devices[b.Device] = state
	}

	state.limit = b
	state.used = IoBudget{Device: b.Device}
	return nil
}

// Charge 在限额内扣减一次设备用量。
func (q *Quota) Charge(cg string, dev Device, op Op, nbytes, iops uint64) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	devices, exists := q.cgroups[cg]
	if !exists {
		return ErrNoCgroup
	}
	state, exists := devices[dev]
	if !exists {
		return ErrNoDevice
	}
	if op != OpRead && op != OpWrite {
		return ErrBadOp
	}

	var limitBPS, limitIOPS uint64
	var usedBPS, usedIOPS *uint64
	if op == OpRead {
		limitBPS, limitIOPS = state.limit.ReadBPS, state.limit.ReadIOPS
		usedBPS, usedIOPS = &state.used.ReadBPS, &state.used.ReadIOPS
	} else {
		limitBPS, limitIOPS = state.limit.WriteBPS, state.limit.WriteIOPS
		usedBPS, usedIOPS = &state.used.WriteBPS, &state.used.WriteIOPS
	}

	if limitIOPS != Unlimited && (iops > limitIOPS || *usedIOPS > limitIOPS-iops) {
		return ErrQuotaExceeded
	}
	if limitBPS != Unlimited && (nbytes > limitBPS || *usedBPS > limitBPS-nbytes) {
		return ErrQuotaExceeded
	}

	*usedBPS = addSaturating(*usedBPS, nbytes)
	*usedIOPS = addSaturating(*usedIOPS, iops)
	return nil
}

func addSaturating(a, b uint64) uint64 {
	if Unlimited-a < b {
		return Unlimited
	}
	return a + b
}

// Remaining 返回 cgroup 下各设备的剩余额度副本。
func (q *Quota) Remaining(cg string) map[Device]IoBudget {
	q.mu.Lock()
	defer q.mu.Unlock()

	devices, exists := q.cgroups[cg]
	if !exists {
		return map[Device]IoBudget{}
	}

	remaining := make(map[Device]IoBudget, len(devices))
	for dev, state := range devices {
		remaining[dev] = IoBudget{
			Device:    dev,
			ReadBPS:   subtractLimit(state.limit.ReadBPS, state.used.ReadBPS),
			WriteBPS:  subtractLimit(state.limit.WriteBPS, state.used.WriteBPS),
			ReadIOPS:  subtractLimit(state.limit.ReadIOPS, state.used.ReadIOPS),
			WriteIOPS: subtractLimit(state.limit.WriteIOPS, state.used.WriteIOPS),
		}
	}
	return remaining
}

func subtractLimit(limit, used uint64) uint64 {
	if limit == Unlimited {
		return Unlimited
	}
	return limit - used
}

// Reset 清零 cgroup 下全部设备的窗口用量。
func (q *Quota) Reset(cg string) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	devices, exists := q.cgroups[cg]
	if !exists {
		return ErrNoCgroup
	}
	for _, state := range devices {
		state.used = IoBudget{Device: state.limit.Device}
	}
	return nil
}

// Snapshot 返回按主次号升序的设备限额与用量。
func (q *Quota) Snapshot(cg string) ([]DeviceBudget, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	devices, exists := q.cgroups[cg]
	if !exists {
		return nil, ErrNoCgroup
	}

	snapshot := make([]DeviceBudget, 0, len(devices))
	for dev, state := range devices {
		limit := state.limit
		used := state.used
		limit.Device = dev
		used.Device = dev
		snapshot = append(snapshot, DeviceBudget{
			Device: dev,
			Limit:  limit,
			Used:   used,
		})
	}
	sort.Slice(snapshot, func(i, j int) bool {
		if snapshot[i].Device.Major != snapshot[j].Device.Major {
			return snapshot[i].Device.Major < snapshot[j].Device.Major
		}
		return snapshot[i].Device.Minor < snapshot[j].Device.Minor
	})
	return snapshot, nil
}

// Devices 返回 cgroup 下按主次号升序的设备列表。
func (q *Quota) Devices(cg string) []Device {
	q.mu.Lock()
	defer q.mu.Unlock()

	devices, exists := q.cgroups[cg]
	if !exists {
		return nil
	}

	result := make([]Device, 0, len(devices))
	for dev := range devices {
		result = append(result, dev)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Major != result[j].Major {
			return result[i].Major < result[j].Major
		}
		return result[i].Minor < result[j].Minor
	})
	return result
}
