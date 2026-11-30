package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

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
func (k KeyRef) Valid() bool { return false }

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
func (v SwapVolume) String() string { return "" }

// Verdict 是一条核验或阻断结论。
type Verdict struct {
	Dev    string
	OK     bool
	Code   string
	Reason string
}

// Auditor 核验 swap 设备的加密状态并维护阻断清单。
type Auditor struct {
	sys SwapSys
}

// NewAuditor 创建核验器。
func NewAuditor(sys SwapSys) *Auditor { return &Auditor{sys: sys} }

// Inspect 读取设备映射表并解析加密属性。
func (a *Auditor) Inspect(dev string) (SwapVolume, error) { return SwapVolume{}, errNotImplemented }

// Verify 依据加密属性给出裁决。
func (a *Auditor) Verify(v SwapVolume) (Verdict, error) { return Verdict{}, errNotImplemented }

// AllowUnencrypted 设置是否放行未加密设备。
func (a *Auditor) AllowUnencrypted(on bool) error { return errNotImplemented }

// KeyRefOf 返回设备使用的密钥引用。
func (a *Auditor) KeyRefOf(v SwapVolume) (KeyRef, error) { return "", errNotImplemented }

// Reuse 按密钥引用聚合设备名。
func Reuse(vols []SwapVolume) map[KeyRef][]string { return nil }

// Block 登记一台设备的阻断结论。
func (a *Auditor) Block(dev string, reason string) error { return errNotImplemented }

// Unblock 撤销一台设备的阻断。
func (a *Auditor) Unblock(dev string) error { return errNotImplemented }

// Blocked 查询设备是否被阻断并返回原因。
func (a *Auditor) Blocked(dev string) (string, bool) { return "", false }

// Violations 返回阻断清单，按设备名升序。
func (a *Auditor) Violations() []Verdict { return nil }
