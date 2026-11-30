package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrEmptyDocument          = errors.New("empty document")
	ErrMalformedDocument      = errors.New("malformed document")
	ErrConflictingResponseKey = errors.New("conflicting response key")
	ErrUnknownFingerprint     = errors.New("unknown fingerprint")
	ErrAllowlistedOperation   = errors.New("operation allowlisted")
	ErrInvalidPolicy          = errors.New("invalid policy")
)

// OpFingerprint 是操作文档归一化后的指纹。
type OpFingerprint string

// Verdict 是白名单裁决结果。
type Verdict int

const (
	VerdictDeny Verdict = iota
	VerdictAllow
)

func (v Verdict) String() string { return "deny" }

// Policy 承载白名单、漂移窗口与缓存容量。
type Policy struct {
	Allowlist     []OpFingerprint
	DriftWindow   time.Duration
	DriftLimit    int
	CacheCapacity int
}

// Arg 是选择集里的一个参数。
type Arg struct {
	Name  string
	Value string
}

// Selection 是已解析的一个字段选择。
type Selection struct {
	Alias      string
	Name       string
	Args       []Arg
	Selections []Selection
}

// Canon 是压平后的一条规范化路径。
type Canon struct {
	Path  string
	Field string
	Args  []string
}

// Snapshot 是计数器与缓存状态的快照。
type Snapshot struct {
	Operations int
	CacheHits  int
	CacheSize  int
	Denied     int
	Drift      map[OpFingerprint]int
}

// Guard 持有白名单快照、指纹缓存与漂移窗口。
type Guard struct {
	policy Policy
}

func NewGuard(policy Policy) *Guard { return &Guard{policy: policy} }

func (g *Guard) Fingerprint(doc []byte) (OpFingerprint, error) { return "", errNotImplemented }

func (g *Guard) Normalize(sel []Selection) []Canon { return nil }

func (g *Guard) Allowed(fp OpFingerprint) Verdict { return VerdictDeny }

func (g *Guard) RecordDrift(fp OpFingerprint, vars map[string]any) (bool, error) {
	return false, errNotImplemented
}

func (g *Guard) Explain(fp OpFingerprint) []string { return nil }

func (g *Guard) ReplaceAllowlist(fps []OpFingerprint) error { return errNotImplemented }

func (g *Guard) Allowlist() []OpFingerprint { return nil }

func (g *Guard) ResetDrift(fp OpFingerprint) {}

func (g *Guard) DriftCount(fp OpFingerprint) int { return 0 }

func (g *Guard) Stats() Snapshot { return Snapshot{} }
