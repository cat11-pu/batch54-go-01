package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	// ErrBadRule 表示规则文本或规则内容不合法。
	ErrBadRule = errors.New("invalid device rule")
	// ErrTooManyRules 表示规则数量超过上限。
	ErrTooManyRules = errors.New("too many device rules")
	// ErrNoRule 表示规则 ID 不存在。
	ErrNoRule = errors.New("device rule not found")
	// ErrBadDevice 表示设备访问请求不合法。
	ErrBadDevice = errors.New("invalid device access")
	// ErrImmutable 表示只读引擎不接受规则变更。
	ErrImmutable = errors.New("engine is immutable")
)

// MaxRules 是单个引擎的规则数量上限。
const MaxRules = 512

// DeviceType 是设备类型，块设备或字符设备。
type DeviceType byte

const (
	// DeviceBlock 表示块设备。
	DeviceBlock DeviceType = 'b'
	// DeviceChar 表示字符设备。
	DeviceChar DeviceType = 'c'
)

// String 返回设备类型文本。
func (d DeviceType) String() string { return "" }

// Perm 是访问权限位集合。
type Perm uint8

const (
	// PermRead 表示读权限。
	PermRead Perm = 1 << iota
	// PermWrite 表示写权限。
	PermWrite
	// PermMknod 表示创建设备节点权限。
	PermMknod
)

// String 返回按 rwm 顺序排列的权限文本。
func (p Perm) String() string { return "" }

// Device 是一次设备访问请求。
type Device struct {
	Type  DeviceType
	Major uint32
	Minor uint32
	Perm  Perm
}

// RuleID 是规则序号。
type RuleID uint64

// DeviceRule 是一条设备白名单或黑名单规则。
type DeviceRule struct {
	All       bool
	Type      DeviceType
	Major     uint32
	Minor     uint32
	WildMajor bool
	WildMinor bool
	Perm      Perm
	Allow     bool
}

// Engine 是按顺序求值的设备规则引擎。
type Engine struct{}

// ParseRule 解析一条规则文本。
func ParseRule(line string) (DeviceRule, error) { return DeviceRule{}, errNotImplemented }

// NewEngine 创建一个可追加规则的空引擎。
func NewEngine() *Engine { return &Engine{} }

// Compile 按输入顺序编译一个只读引擎。
func Compile(rules []DeviceRule) (*Engine, error) { return nil, errNotImplemented }

// AddRule 追加一条规则并返回其 ID。
func (e *Engine) AddRule(r DeviceRule) (RuleID, error) { return 0, errNotImplemented }

// Allow 裁决一次设备访问。
func (e *Engine) Allow(dev Device) (bool, error) { return false, errNotImplemented }

// Remove 按 ID 删除一条规则。
func (e *Engine) Remove(id RuleID) error { return errNotImplemented }

// Explain 返回一次设备访问的裁决说明。
func (e *Engine) Explain(dev Device) string { return "" }

// Default 设置未命中规则时的默认裁决。
func (e *Engine) Default(allow bool) error { return errNotImplemented }

// Rules 按插入顺序返回规则副本。
func (e *Engine) Rules() []DeviceRule { return nil }
