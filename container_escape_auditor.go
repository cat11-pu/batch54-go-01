package task

import (
	"errors"
	"path"
	"sort"
	"strings"
)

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

func (l Level) String() string {
	switch l {
	case LevelNone:
		return "none"
	case LevelLow:
		return "low"
	case LevelMedium:
		return "medium"
	case LevelHigh:
		return "high"
	case LevelCritical:
		return "critical"
	default:
		return "unknown"
	}
}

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
	cfg     AuditorConfig
	allowed map[string]struct{}
	rules   []Rule
}

const (
	defaultMaxMounts       = 256
	defaultMaxCapabilities = 64
)

var canonicalRules = [...]Rule{
	{ID: RuleAppArmorMissing, Level: LevelMedium, Description: "AppArmor profile is missing"},
	{ID: RuleCapDangerous, Level: LevelHigh, Description: "A dangerous capability is granted"},
	{ID: RuleComboHostPIDTrace, Level: LevelCritical, Description: "Host PID namespace is combined with CAP_SYS_PTRACE"},
	{ID: RuleHostPathReadOnly, Level: LevelLow, Description: "A non-sensitive host path is mounted read-only"},
	{ID: RuleHostPathSensitive, Level: LevelCritical, Description: "A sensitive host path is mounted"},
	{ID: RuleHostPathWritable, Level: LevelHigh, Description: "A non-sensitive host path is mounted writable"},
	{ID: RuleHostNamespace, Level: LevelMedium, Description: "A host namespace is shared"},
	{ID: RulePrivescAllowed, Level: LevelHigh, Description: "Privilege escalation is allowed"},
	{ID: RulePrivContainer, Level: LevelCritical, Description: "The container runs in privileged mode"},
	{ID: RuleSeccompMissing, Level: LevelHigh, Description: "A restricting seccomp profile is missing"},
}

func NewAuditor(cfg AuditorConfig) *Auditor {
	rules := make([]Rule, len(canonicalRules))
	copy(rules, canonicalRules[:])

	cfg.AllowedRules = append([]string(nil), cfg.AllowedRules...)
	allowed := make(map[string]struct{}, len(cfg.AllowedRules))
	for _, id := range cfg.AllowedRules {
		allowed[id] = struct{}{}
	}

	return &Auditor{
		cfg:     cfg,
		allowed: allowed,
		rules:   rules,
	}
}

func (a *Auditor) Audit(spec ContainerSpec) (Report, error) {
	normalized, err := NormalizeSpec(spec)
	if err != nil {
		return Report{}, err
	}

	maxMounts := a.cfg.MaxMounts
	if maxMounts <= 0 {
		maxMounts = defaultMaxMounts
	}
	if len(normalized.Mounts) > maxMounts {
		return Report{}, ErrTooManyMounts
	}

	maxCapabilities := a.cfg.MaxCapabilities
	if maxCapabilities <= 0 {
		maxCapabilities = defaultMaxCapabilities
	}
	if len(normalized.Capabilities) > maxCapabilities {
		return Report{}, ErrTooManyCapabilities
	}

	findings := auditNormalizedSpec(normalized)
	SortFindings(findings)

	return Report{
		SpecName: normalized.Name,
		Findings: findings,
		Level:    a.Score(findings),
	}, nil
}

func (a *Auditor) Rules() []Rule {
	return append([]Rule(nil), a.rules...)
}

func (a *Auditor) Score(findings []EscapeFinding) Level {
	level := LevelNone
	for _, finding := range findings {
		if finding.Level > level {
			level = finding.Level
		}
	}
	return level
}

func (a *Auditor) Remediate(f EscapeFinding) Suggestion {
	if !a.hasRule(f.RuleID) {
		return Suggestion{}
	}

	steps := remediationSteps(f.RuleID)
	return Suggestion{
		RuleID: f.RuleID,
		Level:  f.Level,
		Steps:  append([]string(nil), steps...),
	}
}

func (a *Auditor) Diff(prev, next Report) (added, fixed []EscapeFinding) {
	prevFindings := uniqueFindings(prev.Findings)
	nextFindings := uniqueFindings(next.Findings)

	for key, finding := range nextFindings {
		if _, ok := prevFindings[key]; !ok {
			added = append(added, finding)
		}
	}
	for key, finding := range prevFindings {
		if _, ok := nextFindings[key]; !ok {
			fixed = append(fixed, finding)
		}
	}

	SortFindings(added)
	SortFindings(fixed)
	return added, fixed
}

func (a *Auditor) Allow(f EscapeFinding) bool {
	_, ok := a.allowed[f.RuleID]
	return ok
}

func NormalizeSpec(spec ContainerSpec) (ContainerSpec, error) {
	normalized := spec
	normalized.Name = strings.TrimSpace(spec.Name)
	if normalized.Name == "" {
		return ContainerSpec{}, ErrInvalidSpec
	}

	normalized.Capabilities = normalizeCapabilities(spec.Capabilities)
	normalized.CapDrop = normalizeCapabilities(spec.CapDrop)

	normalized.Mounts = make([]Mount, 0, len(spec.Mounts))
	for _, mount := range spec.Mounts {
		switch mount.Kind {
		case "hostPath":
			if !path.IsAbs(mount.Source) {
				return ContainerSpec{}, ErrInvalidSpec
			}
			mount.Source = path.Clean(mount.Source)
		case "emptyDir", "configMap":
			if mount.Source != "" {
				mount.Source = path.Clean(mount.Source)
			}
		default:
			return ContainerSpec{}, ErrInvalidSpec
		}
		normalized.Mounts = append(normalized.Mounts, mount)
	}

	return normalized, nil
}

func FindingKey(f EscapeFinding) string {
	return f.RuleID + "\x00" + f.Path
}

func CountByLevel(findings []EscapeFinding) map[Level]int {
	counts := make(map[Level]int)
	for _, finding := range findings {
		counts[finding.Level]++
	}
	return counts
}

func SortFindings(findings []EscapeFinding) {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Level != findings[j].Level {
			return findings[i].Level > findings[j].Level
		}
		if findings[i].RuleID != findings[j].RuleID {
			return findings[i].RuleID < findings[j].RuleID
		}
		return findings[i].Path < findings[j].Path
	})
}

func normalizeCapabilities(capabilities []string) []string {
	normalized := make([]string, 0, len(capabilities))
	seen := make(map[string]struct{}, len(capabilities))
	for _, capability := range capabilities {
		capability = strings.ToUpper(strings.TrimSpace(capability))
		if capability == "" {
			continue
		}
		if _, ok := seen[capability]; ok {
			continue
		}
		seen[capability] = struct{}{}
		normalized = append(normalized, capability)
	}
	sort.Strings(normalized)
	return normalized
}

func auditNormalizedSpec(spec ContainerSpec) []EscapeFinding {
	var findings []EscapeFinding
	seen := make(map[string]struct{})
	add := func(finding EscapeFinding) {
		key := FindingKey(finding)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		findings = append(findings, finding)
	}

	if spec.Privileged {
		add(EscapeFinding{
			RuleID: RulePrivContainer,
			Level:  LevelCritical,
			Detail: "container is running in privileged mode",
		})
	}

	hostNamespaceDetail := namespaceSharingDetail(spec)
	if hostNamespaceDetail != "" {
		add(EscapeFinding{
			RuleID: RuleHostNamespace,
			Level:  LevelMedium,
			Detail: hostNamespaceDetail,
		})
	}

	dropped := make(map[string]struct{}, len(spec.CapDrop))
	for _, capability := range spec.CapDrop {
		dropped[capability] = struct{}{}
	}

	effectiveCapabilities := make(map[string]struct{}, len(spec.Capabilities))
	for _, capability := range spec.Capabilities {
		if _, isDropped := dropped[capability]; isDropped {
			continue
		}
		effectiveCapabilities[capability] = struct{}{}
	}

	if spec.HostPID {
		if _, ok := effectiveCapabilities["SYS_PTRACE"]; ok {
			add(EscapeFinding{
				RuleID: RuleComboHostPIDTrace,
				Level:  LevelCritical,
				Detail: "host PID namespace and CAP_SYS_PTRACE are both enabled",
			})
		}
	}

	for _, mount := range spec.Mounts {
		if mount.Kind != "hostPath" {
			continue
		}

		switch {
		case sensitiveHostPath(mount.Source):
			add(EscapeFinding{
				RuleID: RuleHostPathSensitive,
				Level:  LevelCritical,
				Path:   mount.Source,
				Detail: "sensitive host path is mounted",
			})
		case mount.ReadOnly:
			add(EscapeFinding{
				RuleID: RuleHostPathReadOnly,
				Level:  LevelLow,
				Path:   mount.Source,
				Detail: "host path is mounted read-only",
			})
		default:
			add(EscapeFinding{
				RuleID: RuleHostPathWritable,
				Level:  LevelHigh,
				Path:   mount.Source,
				Detail: "host path is mounted writable",
			})
		}
	}

	seccomp := strings.TrimSpace(spec.SeccompProfile)
	if seccomp == "" || strings.EqualFold(seccomp, "unconfined") {
		add(EscapeFinding{
			RuleID: RuleSeccompMissing,
			Level:  LevelHigh,
			Detail: "seccomp profile is empty or unconfined",
		})
	}

	if strings.TrimSpace(spec.AppArmorProfile) == "" {
		add(EscapeFinding{
			RuleID: RuleAppArmorMissing,
			Level:  LevelMedium,
			Detail: "AppArmor profile is empty",
		})
	}

	if spec.AllowPrivilegeEscalation {
		add(EscapeFinding{
			RuleID: RulePrivescAllowed,
			Level:  LevelHigh,
			Detail: "allowPrivilegeEscalation is enabled",
		})
	}

	for _, capability := range spec.Capabilities {
		if _, isDropped := dropped[capability]; isDropped {
			continue
		}

		level, dangerous := dangerousCapabilityLevel(capability)
		if !dangerous {
			continue
		}
		add(EscapeFinding{
			RuleID: RuleCapDangerous,
			Level:  level,
			Path:   capability,
			Detail: "dangerous capability is granted",
		})
	}

	return findings
}

func namespaceSharingDetail(spec ContainerSpec) string {
	var namespaces []string
	if spec.HostPID {
		namespaces = append(namespaces, "hostPID")
	}
	if spec.HostNetwork {
		namespaces = append(namespaces, "hostNetwork")
	}
	if spec.HostIPC {
		namespaces = append(namespaces, "hostIPC")
	}
	if len(namespaces) == 0 {
		return ""
	}
	return "container shares host namespaces: " + strings.Join(namespaces, ", ")
}

func sensitiveHostPath(source string) bool {
	switch source {
	case "/", "/proc", "/sys", "/var/run/docker.sock", "/run/containerd/containerd.sock":
		return true
	default:
		return false
	}
}

func dangerousCapabilityLevel(capability string) (Level, bool) {
	switch capability {
	case "SYS_ADMIN", "SYS_MODULE":
		return LevelHigh, true
	case "SYS_PTRACE", "NET_ADMIN":
		return LevelMedium, true
	default:
		return LevelNone, false
	}
}

func uniqueFindings(findings []EscapeFinding) map[string]EscapeFinding {
	unique := make(map[string]EscapeFinding, len(findings))
	for _, finding := range findings {
		key := FindingKey(finding)
		if _, ok := unique[key]; !ok {
			unique[key] = finding
		}
	}
	return unique
}

func (a *Auditor) hasRule(ruleID string) bool {
	index := sort.Search(len(a.rules), func(i int) bool {
		return a.rules[i].ID >= ruleID
	})
	return index < len(a.rules) && a.rules[index].ID == ruleID
}

func remediationSteps(ruleID string) []string {
	switch ruleID {
	case RuleAppArmorMissing:
		return []string{
			"Assign an enforcing AppArmor profile to the container.",
			"Re-audit the container and verify APPARMOR_MISSING is no longer reported.",
		}
	case RuleCapDangerous:
		return []string{
			"Remove the dangerous capability from the container capability list.",
			"Grant only the minimum capability required by the workload.",
			"Re-audit the container and verify CAP_DANGEROUS is no longer reported.",
		}
	case RuleComboHostPIDTrace:
		return []string{
			"Disable hostPID so the container uses its own PID namespace.",
			"Remove CAP_SYS_PTRACE unless process tracing is strictly required.",
			"Re-audit the container and verify COMBO_HOSTPID_PTRACE is no longer reported.",
		}
	case RuleHostPathReadOnly:
		return []string{
			"Remove the host path mount when the workload does not require it.",
			"Replace the host path with a narrowly scoped volume.",
			"Re-audit the container and verify HOSTPATH_READONLY is no longer reported.",
		}
	case RuleHostPathSensitive:
		return []string{
			"Remove the sensitive host path mount immediately.",
			"Replace it with an isolated volume containing only required data.",
			"Re-audit the container and verify HOSTPATH_SENSITIVE is no longer reported.",
		}
	case RuleHostPathWritable:
		return []string{
			"Set the host path mount to read-only or remove it.",
			"Restrict the mount to the smallest required host path.",
			"Re-audit the container and verify HOSTPATH_WRITABLE is no longer reported.",
		}
	case RuleHostNamespace:
		return []string{
			"Disable hostPID, hostNetwork, and hostIPC for the container.",
			"Use isolated container namespaces and explicit network configuration.",
			"Re-audit the container and verify HOST_NAMESPACE is no longer reported.",
		}
	case RulePrivescAllowed:
		return []string{
			"Set allowPrivilegeEscalation to false.",
			"Re-audit the container and verify PRIVESC_ALLOWED is no longer reported.",
		}
	case RulePrivContainer:
		return []string{
			"Disable privileged mode on the container.",
			"Replace privileged mode with explicit capabilities and device access.",
			"Re-audit the container and verify PRIV_CONTAINER is no longer reported.",
		}
	case RuleSeccompMissing:
		return []string{
			"Apply the runtime default seccomp profile or a stricter custom profile.",
			"Re-audit the container and verify SECCOMP_MISSING is no longer reported.",
		}
	default:
		return nil
	}
}
