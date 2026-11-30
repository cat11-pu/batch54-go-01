package task

import "errors"

var (
	errNotImplemented      = errors.New("not implemented")
	ErrInvalidSpec         = errors.New("invalid spec")
	ErrTooManyMounts       = errors.New("too many mounts")
	ErrTooManyCapabilities = errors.New("too many capabilities")
	ErrUnknownRule         = errors.New("unknown rule")
)

// Level is the severity of one finding or of a whole report.
type Level int

const (
	LevelNone Level = iota
	LevelLow
	LevelMedium
	LevelHigh
	LevelCritical
)

func (l Level) String() string { return "" }

// Mount is one mount entry of a container spec.
type Mount struct {
	Kind     string
	Source   string
	ReadOnly bool
}

// ContainerSpec is the static description of one container under audit.
type ContainerSpec struct {
	Name                     string
	Privileged               bool
	HostPID                  bool
	HostNetwork              bool
	HostIPC                  bool
	Capabilities             []string
	CapDrop                  []string
	Mounts                   []Mount
	SeccompProfile           string
	AppArmorProfile          string
	AllowPrivilegeEscalation bool
}

// Rule identifiers reported by the auditor.
const (
	RuleAppArmorMissing   = "APPARMOR_MISSING"
	RuleCapDangerous      = "CAP_DANGEROUS"
	RuleComboHostPIDTrace = "COMBO_HOSTPID_PTRACE"
	RuleHostPathReadOnly  = "HOSTPATH_READONLY"
	RuleHostPathSensitive = "HOSTPATH_SENSITIVE"
	RuleHostPathWritable  = "HOSTPATH_WRITABLE"
	RuleHostNamespace     = "HOST_NAMESPACE"
	RulePrivescAllowed    = "PRIVESC_ALLOWED"
	RulePrivContainer     = "PRIV_CONTAINER"
	RuleSeccompMissing    = "SECCOMP_MISSING"
)

// EscapeFinding is one audit hit.
type EscapeFinding struct {
	RuleID string
	Level  Level
	Path   string
	Detail string
}

// Rule describes one entry of the immutable rule table.
type Rule struct {
	ID          string
	Level       Level
	Description string
}

// Suggestion is the remediation advice for one finding.
type Suggestion struct {
	RuleID string
	Level  Level
	Steps  []string
}

// Report is the audit result for one container spec.
type Report struct {
	SpecName string
	Findings []EscapeFinding
	Level    Level
}

// AuditorConfig tunes limits and the operator allow list.
type AuditorConfig struct {
	MaxMounts       int
	MaxCapabilities int
	AllowedRules    []string
}

// Auditor is stateless with respect to audit input; the rule table is an
// immutable ordered snapshot.
type Auditor struct {
	cfg AuditorConfig
}

func NewAuditor(cfg AuditorConfig) *Auditor { return &Auditor{cfg: cfg} }

func (a *Auditor) Audit(spec ContainerSpec) (Report, error) {
	return Report{}, errNotImplemented
}

func (a *Auditor) Rules() []Rule { return nil }

func (a *Auditor) Score(findings []EscapeFinding) Level { return LevelNone }

func (a *Auditor) Remediate(f EscapeFinding) Suggestion { return Suggestion{} }

func (a *Auditor) Diff(prev, next Report) (added, fixed []EscapeFinding) {
	return nil, nil
}

func (a *Auditor) Allow(f EscapeFinding) bool { return false }

func NormalizeSpec(spec ContainerSpec) (ContainerSpec, error) {
	return ContainerSpec{}, errNotImplemented
}

func FindingKey(f EscapeFinding) string { return "" }

func CountByLevel(findings []EscapeFinding) map[Level]int { return nil }

func SortFindings(findings []EscapeFinding) {}
