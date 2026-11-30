package task

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

var (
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
func (d DeviceType) String() string {
	switch d {
	case DeviceBlock:
		return "b"
	case DeviceChar:
		return "c"
	default:
		return "?"
	}
}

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
func (p Perm) String() string {
	var b strings.Builder
	if p&PermRead != 0 {
		b.WriteByte('r')
	}
	if p&PermWrite != 0 {
		b.WriteByte('w')
	}
	if p&PermMknod != 0 {
		b.WriteByte('m')
	}
	return b.String()
}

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
type Engine struct {
	mu           sync.RWMutex
	rules        []ruleEntry
	nextID       RuleID
	defaultAllow bool
	immutable    bool
}

// ruleEntry 是引擎内部保存的带 ID 规则。
type ruleEntry struct {
	id   RuleID
	rule DeviceRule
}

// ParseRule 解析一条规则文本。
func ParseRule(line string) (DeviceRule, error) {
	fields := strings.Fields(line)
	if len(fields) == 1 && fields[0] == "a" {
		return DeviceRule{All: true, Allow: true}, nil
	}
	if len(fields) != 3 {
		return DeviceRule{}, ErrBadRule
	}
	var rule DeviceRule
	switch fields[0] {
	case "b":
		rule.Type = DeviceBlock
	case "c":
		rule.Type = DeviceChar
	default:
		return DeviceRule{}, ErrBadRule
	}
	major, minor, ok := strings.Cut(fields[1], ":")
	if !ok {
		return DeviceRule{}, ErrBadRule
	}
	if err := parseNumber(major, &rule.Major, &rule.WildMajor); err != nil {
		return DeviceRule{}, err
	}
	if err := parseNumber(minor, &rule.Minor, &rule.WildMinor); err != nil {
		return DeviceRule{}, err
	}
	perm, err := parsePerm(fields[2])
	if err != nil {
		return DeviceRule{}, err
	}
	rule.Perm = perm
	rule.Allow = true
	return rule, nil
}

// parseNumber 解析主/次设备号，星号表示通配。
func parseNumber(s string, num *uint32, wild *bool) error {
	if s == "*" {
		*wild = true
		return nil
	}
	v, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return ErrBadRule
	}
	*num = uint32(v)
	return nil
}

// parsePerm 解析 rwm 权限文本。
func parsePerm(s string) (Perm, error) {
	if s == "" {
		return 0, ErrBadRule
	}
	var p Perm
	for _, c := range s {
		switch c {
		case 'r':
			p |= PermRead
		case 'w':
			p |= PermWrite
		case 'm':
			p |= PermMknod
		default:
			return 0, ErrBadRule
		}
	}
	return p, nil
}

// NewEngine 创建一个可追加规则的空引擎。
func NewEngine() *Engine { return &Engine{nextID: 1} }

// Compile 按输入顺序编译一个只读引擎。
func Compile(rules []DeviceRule) (*Engine, error) {
	if len(rules) > MaxRules {
		return nil, ErrTooManyRules
	}
	e := &Engine{nextID: 1, immutable: true}
	for _, r := range rules {
		if err := validateRule(r); err != nil {
			return nil, err
		}
		e.rules = append(e.rules, ruleEntry{id: e.nextID, rule: r})
		e.nextID++
	}
	return e, nil
}

// validateRule 校验规则内容是否合法。
func validateRule(r DeviceRule) error {
	if r.All {
		return nil
	}
	if r.Type != DeviceBlock && r.Type != DeviceChar {
		return ErrBadRule
	}
	if r.Perm == 0 {
		return ErrBadRule
	}
	return nil
}

// AddRule 追加一条规则并返回其 ID。
func (e *Engine) AddRule(r DeviceRule) (RuleID, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.immutable {
		return 0, ErrImmutable
	}
	if err := validateRule(r); err != nil {
		return 0, err
	}
	if len(e.rules) >= MaxRules {
		return 0, ErrTooManyRules
	}
	if r.All {
		e.rules = e.rules[:0]
	}
	id := e.nextID
	e.nextID++
	e.rules = append(e.rules, ruleEntry{id: id, rule: r})
	return id, nil
}

// Allow 裁决一次设备访问。
func (e *Engine) Allow(dev Device) (bool, error) {
	if dev.Type != DeviceBlock && dev.Type != DeviceChar {
		return false, ErrBadDevice
	}
	if dev.Perm == 0 {
		return false, ErrBadDevice
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	allowed, _ := e.decide(dev)
	return allowed, nil
}

// decide 按顺序求值，末条命中规则获胜。
func (e *Engine) decide(dev Device) (bool, *ruleEntry) {
	var matched *ruleEntry
	for i := range e.rules {
		if matches(e.rules[i].rule, dev) {
			matched = &e.rules[i]
		}
	}
	if matched == nil {
		return e.defaultAllow, nil
	}
	r := matched.rule
	if !r.All && dev.Perm&^r.Perm != 0 {
		return false, matched
	}
	return r.Allow, matched
}

// matches 判断规则是否命中设备，通配只放宽对应字段。
func matches(r DeviceRule, dev Device) bool {
	if r.All {
		return true
	}
	if r.Type != dev.Type {
		return false
	}
	if !r.WildMajor && r.Major != dev.Major {
		return false
	}
	if !r.WildMinor && r.Minor != dev.Minor {
		return false
	}
	return true
}

// Remove 按 ID 删除一条规则。
func (e *Engine) Remove(id RuleID) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.immutable {
		return ErrImmutable
	}
	for i := range e.rules {
		if e.rules[i].id == id {
			e.rules = append(e.rules[:i], e.rules[i+1:]...)
			return nil
		}
	}
	return ErrNoRule
}

// Explain 返回一次设备访问的裁决说明。
func (e *Engine) Explain(dev Device) string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	allowed, matched := e.decide(dev)
	if matched == nil {
		if allowed {
			return "no rule matched: default allow"
		}
		return "no rule matched: default deny"
	}
	verdict := "deny"
	if allowed {
		verdict = "allow"
	}
	return fmt.Sprintf("matched rule %d: %s", matched.id, verdict)
}

// Default 设置未命中规则时的默认裁决。
func (e *Engine) Default(allow bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.defaultAllow = allow
	return nil
}

// Rules 按插入顺序返回规则副本。
func (e *Engine) Rules() []DeviceRule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]DeviceRule, len(e.rules))
	for i, entry := range e.rules {
		out[i] = entry.rule
	}
	return out
}
