package task

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	ErrPlainSwap     = errors.New("plain swap")
	ErrNoMapping     = errors.New("no dm mapping")
	ErrNoKeyring     = errors.New("key not in keyring")
	ErrNoKey         = errors.New("no key reference")
	ErrInvalidDevice = errors.New("invalid device")
)

// SwapSys 抽象设备映射表与内核密钥环的读取。
type SwapSys interface {
	ReadTable(dev string) ([]string, error)
	KeyringHas(ref string) (bool, error)
}

// KeyRef 是密钥引用标识。
type KeyRef string

// Valid 报告引用是否非空。
func (k KeyRef) Valid() bool { return k != "" }

// SwapVolume 是一块 swap 设备的核验结果。
type SwapVolume struct {
	Dev       string
	Mapped    bool
	Cipher    string
	KeyRef    KeyRef
	Keyring   bool
	Encrypted bool
}

// String 返回设备的简短描述。
func (v SwapVolume) String() string {
	state := "plain"
	if v.Encrypted {
		state = "encrypted"
	} else if !v.Mapped {
		state = "unmapped"
	}
	return v.Dev + ": " + state
}

// Verdict 是一条核验或阻断结论。
type Verdict struct {
	Dev    string
	OK     bool
	Code   string
	Reason string
}

// Auditor 核验 swap 设备的加密状态并维护阻断清单。
type Auditor struct {
	sys     SwapSys
	waive   atomic.Bool
	mu      sync.RWMutex
	blocked map[string]string
}

// NewAuditor 创建核验器。
func NewAuditor(sys SwapSys) *Auditor {
	return &Auditor{sys: sys, blocked: make(map[string]string)}
}

// parseCryptTable 从 dm 表项中解析 crypt 目标的 cipher、key 与 keyring 字段。
// 只有目标类型为 crypt 的表项才算有效映射；字段出现顺序不影响解析结果。
func parseCryptTable(rows []string) (mapped bool, cipher, key, keyring string) {
	for _, row := range rows {
		fields := strings.Fields(row)
		if len(fields) == 0 || fields[0] != "crypt" {
			continue
		}
		mapped = true
		for _, field := range fields[1:] {
			name, value, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			switch name {
			case "cipher":
				cipher = value
			case "key":
				key = value
			case "keyring":
				keyring = value
			}
		}
	}
	return mapped, cipher, key, keyring
}

// Inspect 读取设备映射表并解析加密属性。
func (a *Auditor) Inspect(dev string) (SwapVolume, error) {
	if dev == "" {
		return SwapVolume{}, ErrInvalidDevice
	}

	rows, err := a.sys.ReadTable(dev)
	if err != nil {
		return SwapVolume{}, err
	}

	vol := SwapVolume{Dev: dev}
	mapped, cipher, key, _ := parseCryptTable(rows)
	if !mapped {
		return vol, nil
	}

	vol.Mapped = true
	vol.Cipher = cipher
	vol.KeyRef = KeyRef(key)

	if vol.KeyRef.Valid() {
		has, err := a.sys.KeyringHas(key)
		if err != nil {
			return SwapVolume{}, err
		}
		vol.Keyring = has
	}

	vol.Encrypted = cipher != "" && cipher != "plain" && vol.Keyring
	return vol, nil
}

// Verify 依据加密属性给出裁决。
func (a *Auditor) Verify(v SwapVolume) (Verdict, error) {
	verdict := Verdict{Dev: v.Dev}

	if !v.Mapped {
		verdict.Code = "no-mapping"
		verdict.Reason = ErrNoMapping.Error()
		return verdict, ErrNoMapping
	}
	if !v.Keyring {
		verdict.Code = "no-keyring"
		verdict.Reason = ErrNoKeyring.Error()
		return verdict, ErrNoKeyring
	}
	if v.Encrypted {
		verdict.OK = true
		verdict.Code = "ok"
		return verdict, nil
	}
	if a.waive.Load() {
		verdict.OK = true
		verdict.Code = "waived"
		return verdict, nil
	}

	verdict.Code = "plain"
	verdict.Reason = ErrPlainSwap.Error()
	return verdict, ErrPlainSwap
}

// AllowUnencrypted 设置是否放行未加密设备。
func (a *Auditor) AllowUnencrypted(on bool) error {
	a.waive.Store(on)
	return nil
}

// KeyRefOf 返回设备使用的密钥引用。
func (a *Auditor) KeyRefOf(v SwapVolume) (KeyRef, error) {
	if !v.KeyRef.Valid() {
		return "", ErrNoKey
	}
	return v.KeyRef, nil
}

// Reuse 按密钥引用聚合设备名。
func Reuse(vols []SwapVolume) map[KeyRef][]string {
	groups := make(map[KeyRef][]string)
	for _, vol := range vols {
		if !vol.KeyRef.Valid() {
			continue
		}
		groups[vol.KeyRef] = append(groups[vol.KeyRef], vol.Dev)
	}
	for ref, devs := range groups {
		sort.Strings(devs)
		groups[ref] = devs
	}
	return groups
}

// Block 登记一台设备的阻断结论。
func (a *Auditor) Block(dev string, reason string) error {
	if dev == "" {
		return ErrInvalidDevice
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.blocked[dev]; !exists {
		a.blocked[dev] = reason
	}
	return nil
}

// Unblock 撤销一台设备的阻断。
func (a *Auditor) Unblock(dev string) error {
	if dev == "" {
		return ErrInvalidDevice
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.blocked, dev)
	return nil
}

// Blocked 查询设备是否被阻断并返回原因。
func (a *Auditor) Blocked(dev string) (string, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	reason, ok := a.blocked[dev]
	return reason, ok
}

// Violations 返回阻断清单，按设备名升序。
func (a *Auditor) Violations() []Verdict {
	a.mu.RLock()
	snapshot := make([]Verdict, 0, len(a.blocked))
	for dev, reason := range a.blocked {
		snapshot = append(snapshot, Verdict{Dev: dev, Code: "blocked", Reason: reason})
	}
	a.mu.RUnlock()

	sort.Slice(snapshot, func(i, j int) bool { return snapshot[i].Dev < snapshot[j].Dev })
	return snapshot
}
