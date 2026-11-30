package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidVersion      = errors.New("invalid version")
	ErrInvalidSum          = errors.New("invalid sum")
	ErrPinConflict         = errors.New("pin conflict")
	ErrTooManyDependencies = errors.New("too many dependencies")
	ErrUnknownModule       = errors.New("unknown module")
)

// Level 是来源问题的风险级别。
type Level string

const (
	LevelNone     Level = "none"
	LevelLow      Level = "low"
	LevelMedium   Level = "medium"
	LevelHigh     Level = "high"
	LevelCritical Level = "critical"
)

// 审计规则。
const (
	RuleMissingSum       = "missing_sum"
	RuleScopeFromPublic  = "scope_from_public"
	RuleSumMismatch      = "sum_mismatch"
	RuleTyposquat        = "typosquat"
	RuleUnresolvedScope  = "unresolved_scope"
	RuleReplaceUnaudited = "replace_unaudited"
)

// LockEntry 是锁文件中的一条依赖。
type LockEntry struct {
	Name    string
	Version string
	Sum     string
	Replace string
}

// Lockfile 是一个只读的锁文件快照。
type Lockfile struct {
	Dependencies []LockEntry
}

// ResolverConfig 是解析配置。
type ResolverConfig struct {
	PrivateScopes map[string]string
	PublicProxy   string
	MaxDeps       int
}

// IndexEntry 是离线镜像索引中的一条记录。
type IndexEntry struct {
	Name    string
	Version string
	Sum     string
	Source  string
}

// Finding 是一条来源审计发现。
type Finding struct {
	Name    string
	Version string
	Rule    string
	Level   Level
	Detail  string
}

// RegistryOrigin 描述一个依赖的实际来源。
type RegistryOrigin struct {
	Name    string
	Version string
	Source  string
	Scope   string
	Public  bool
	Sum     string
}

// ProvenanceAuditor 按命名空间归属审计依赖来源。
type ProvenanceAuditor struct {
	cfg   ResolverConfig
	index []IndexEntry
	pins  map[string]string
}

// NewProvenanceAuditor 创建来源审计器。
func NewProvenanceAuditor(cfg ResolverConfig, index []IndexEntry) *ProvenanceAuditor {
	return &ProvenanceAuditor{cfg: cfg, index: index}
}

// Audit 审计整份锁文件并返回去重后的发现。
func (p *ProvenanceAuditor) Audit(lock Lockfile, cfg ResolverConfig) ([]Finding, error) {
	return nil, errNotImplemented
}

// ResolveSource 返回依赖的注册来源。
func (p *ProvenanceAuditor) ResolveSource(name string) (RegistryOrigin, error) {
	return RegistryOrigin{}, errNotImplemented
}

// ScopeOwned 判断作用域是否归私有命名空间所有。
func (p *ProvenanceAuditor) ScopeOwned(scope string) bool { return false }

// CompareVersion 按语义化版本比较两个版本。
func (p *ProvenanceAuditor) CompareVersion(a, b string) (int, error) {
	return 0, errNotImplemented
}

// IntegrityMatch 比较依赖与索引中的摘要。
func (p *ProvenanceAuditor) IntegrityMatch(name, version, sum string) (bool, error) {
	return false, errNotImplemented
}

// Pin 固定依赖版本与摘要。
func (p *ProvenanceAuditor) Pin(name, version, sum string) error { return errNotImplemented }

// Pins 返回已固定依赖的快照。
func (p *ProvenanceAuditor) Pins() map[string]string { return nil }

// Scopes 返回已声明的私有前缀，升序唯一。
func (p *ProvenanceAuditor) Scopes() []string { return nil }

// LevelForRule 返回规则对应的风险级别。
func (p *ProvenanceAuditor) LevelForRule(rule string) Level { return "" }

// RuleOrder 返回发现的固定规则顺序。
func (p *ProvenanceAuditor) RuleOrder() []string { return nil }

// Label 返回 name@version 形式的标签。
func (o RegistryOrigin) Label() string { return "" }
