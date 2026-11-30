package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidHost   = errors.New("invalid host")
	ErrInvalidChain  = errors.New("invalid chain")
	ErrChainMismatch = errors.New("chain does not start with host")
	ErrProbeQuota    = errors.New("probe quota exceeded")
	ErrNonceUsed     = errors.New("nonce already used")
	ErrClaimMismatch = errors.New("claim does not match host")
)

// HostState 是单台主机的别名观察状态。
type HostState string

const (
	StateUnknown      HostState = "unknown"
	StateObserved     HostState = "observed"
	StateCandidate    HostState = "candidate"
	StateVerified     HostState = "verified"
	StateClaimed      HostState = "claimed"
	StateCycle        HostState = "cycle"
	StateChainTooLong HostState = "chain_too_long"
	StateSafe         HostState = "safe"
)

// ClaimState 是终点资源的认领状态。
type ClaimState string

const (
	ClaimUnclaimed ClaimState = "unclaimed"
	ClaimClaimed   ClaimState = "claimed"
	ClaimUnknown   ClaimState = "unknown"
)

// Level 是悬空别名的风险级别。
type Level string

const (
	LevelNone     Level = "none"
	LevelLow      Level = "low"
	LevelMedium   Level = "medium"
	LevelHigh     Level = "high"
	LevelCritical Level = "critical"
)

// Matcher 是指纹库中的一条匹配规则。
type Matcher struct {
	Provider     string
	StatusCode   int
	BodyContains string
}

// ProbeResult 是一次终点探测的结果。
type ProbeResult struct {
	StatusCode int
	Body       string
	NXDomain   bool
	Err        string
}

// AliasConfig 控制探测配额与链长上限。
type AliasConfig struct {
	MaxProbes int
	MaxChain  int
}

// DanglingAlias 是可复用的悬空别名核验器，同时承载单次观察的快照。
type DanglingAlias struct {
	Host     string
	Chain    []string
	Provider string
	Status   HostState
	Level    Level
	Evidence []string

	cfg    AliasConfig
	mu     *sync.Mutex
	hosts  map[string]HostState
	probes map[string]int
	chains map[string][]string
	nonces map[string]string
}

// NewDanglingAlias 创建悬空别名核验器。
func NewDanglingAlias(cfg AliasConfig) *DanglingAlias {
	return &DanglingAlias{cfg: cfg}
}

// Observe 记录一次 CNAME 链观察并返回快照。
func (d *DanglingAlias) Observe(host string, chain []string, probe ProbeResult) (DanglingAlias, error) {
	return DanglingAlias{}, errNotImplemented
}

// Fingerprint 返回提供方的匹配规则副本。
func (d *DanglingAlias) Fingerprint(provider string) []Matcher { return nil }

// Classify 根据探测结果判断终点认领状态。
func (d *DanglingAlias) Classify(probe ProbeResult) ClaimState { return "" }

// VerifyClaim 核验一次性接管声明。
func (d *DanglingAlias) VerifyClaim(host, nonce string) (bool, error) {
	return false, errNotImplemented
}

// Score 根据别名快照给出风险级别。
func (d *DanglingAlias) Score(alias DanglingAlias) Level { return "" }

// State 返回主机当前状态。
func (d *DanglingAlias) State(host string) HostState { return "" }

// Probes 返回主机已使用的探测次数。
func (d *DanglingAlias) Probes(host string) int { return 0 }

// ChainDepth 返回 CNAME 链的跳数。
func (d *DanglingAlias) ChainDepth(chain []string) int { return 0 }

// HasCycle 判断 CNAME 链是否存在环或自引用。
func (d *DanglingAlias) HasCycle(chain []string) bool { return false }

// Providers 返回指纹库中的提供方，升序唯一。
func (d *DanglingAlias) Providers() []string { return nil }

// Reset 清空主机状态、探测计数与 nonce 记录。
func (d *DanglingAlias) Reset() {}

// EvidenceFor 返回主机的观察证据副本。
func (d *DanglingAlias) EvidenceFor(host string) []string { return nil }

// Summary 返回快照的单行摘要。
func (d *DanglingAlias) Summary(alias DanglingAlias) string { return "" }
