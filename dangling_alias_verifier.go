package task

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var (
	ErrInvalidHost   = errors.New("invalid host")
	ErrInvalidChain  = errors.New("invalid chain")
	ErrChainMismatch = errors.New("chain does not start with host")
	ErrProbeQuota    = errors.New("probe quota exceeded")
	ErrNonceUsed     = errors.New("nonce already used")
	ErrClaimMismatch = errors.New("claim does not match host")
)

const (
	defaultMaxProbes = 20
	defaultMaxChain  = 5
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

	cfg           AliasConfig
	mu            *sync.Mutex
	hosts         map[string]HostState
	probes        map[string]int
	chains        map[string][]string
	nonces        map[string]string
	evidence      map[string][]string
	hostProviders map[string]string
}

var builtinFingerprints = map[string][]Matcher{
	"aws-s3": {
		{Provider: "aws-s3", StatusCode: 404, BodyContains: "NoSuchBucket"},
		{Provider: "aws-s3", StatusCode: 404, BodyContains: "NoSuchKey"},
		{Provider: "aws-s3", StatusCode: 404, BodyContains: "The specified bucket does not exist"},
	},
	"azure-blob": {
		{Provider: "azure-blob", StatusCode: 404, BodyContains: "BlobNotFound"},
		{Provider: "azure-blob", StatusCode: 404, BodyContains: "ContainerNotFound"},
		{Provider: "azure-blob", StatusCode: 404, BodyContains: "The specified blob does not exist"},
		{Provider: "azure-blob", StatusCode: 404, BodyContains: "The specified container does not exist"},
		{Provider: "azure-blob", StatusCode: 404, BodyContains: "InvalidBlobOrBlock"},
	},
	"github-pages": {
		{Provider: "github-pages", StatusCode: 404, BodyContains: "There isn't a GitHub Pages site here"},
		{Provider: "github-pages", StatusCode: 404, BodyContains: "GitHub Pages site not found"},
		{Provider: "github-pages", StatusCode: 404, BodyContains: "Site not found"},
	},
}

// NewDanglingAlias 创建悬空别名核验器。
func NewDanglingAlias(cfg AliasConfig) *DanglingAlias {
	if cfg.MaxProbes <= 0 {
		cfg.MaxProbes = defaultMaxProbes
	}
	if cfg.MaxChain <= 0 {
		cfg.MaxChain = defaultMaxChain
	}

	return &DanglingAlias{
		cfg:           cfg,
		mu:            &sync.Mutex{},
		hosts:         make(map[string]HostState),
		probes:        make(map[string]int),
		chains:        make(map[string][]string),
		nonces:        make(map[string]string),
		evidence:      make(map[string][]string),
		hostProviders: make(map[string]string),
	}
}

// Observe 记录一次 CNAME 链观察并返回快照。
func (d *DanglingAlias) Observe(host string, chain []string, probe ProbeResult) (DanglingAlias, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return DanglingAlias{}, ErrInvalidHost
	}
	if len(chain) == 0 {
		return DanglingAlias{}, ErrInvalidChain
	}

	normalized := make([]string, len(chain))
	for i, hop := range chain {
		hop = strings.TrimSpace(hop)
		if hop == "" {
			return DanglingAlias{}, ErrInvalidChain
		}
		normalized[i] = hop
	}
	if normalized[0] != host {
		return DanglingAlias{}, ErrChainMismatch
	}

	d.ensureInitialized()
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.probes[host] >= d.cfg.MaxProbes {
		return DanglingAlias{}, ErrProbeQuota
	}
	d.probes[host]++

	state, provider, evidence := d.classifyObservation(host, normalized, probe)
	level := d.Score(DanglingAlias{Status: state})

	current, seen := d.hosts[host]
	if !seen {
		current = StateUnknown
	}
	if stateRank(state) >= stateRank(current) {
		d.hosts[host] = state
		d.chains[host] = cloneStrings(normalized)
		d.evidence[host] = cloneStrings(evidence)
		d.hostProviders[host] = provider
	} else {
		state = current
		normalized = cloneStrings(d.chains[host])
		provider = d.hostProviders[host]
		evidence = cloneStrings(d.evidence[host])
		level = d.Score(DanglingAlias{Status: state})
	}

	return DanglingAlias{
		Host:     host,
		Chain:    cloneStrings(normalized),
		Provider: provider,
		Status:   state,
		Level:    level,
		Evidence: cloneStrings(evidence),
	}, nil
}

// Fingerprint 返回提供方的匹配规则副本。
func (d *DanglingAlias) Fingerprint(provider string) []Matcher {
	provider = strings.ToLower(strings.TrimSpace(provider))
	rules, ok := builtinFingerprints[provider]
	if !ok {
		return []Matcher{}
	}
	return cloneMatchers(rules)
}

// Classify 根据探测结果判断终点认领状态。
func (d *DanglingAlias) Classify(probe ProbeResult) ClaimState {
	if probe.NXDomain || isNXDomainError(probe.Err) {
		return ClaimUnclaimed
	}
	if probe.StatusCode == 404 {
		if _, ok := matchProvider(probe); ok {
			return ClaimUnclaimed
		}
		return ClaimUnknown
	}
	if probe.StatusCode == 401 || probe.StatusCode == 403 {
		return ClaimClaimed
	}
	return ClaimUnknown
}

// VerifyClaim 核验一次性接管声明。
func (d *DanglingAlias) VerifyClaim(host, nonce string) (bool, error) {
	host = strings.TrimSpace(host)
	nonce = strings.TrimSpace(nonce)
	if host == "" {
		return false, ErrInvalidHost
	}
	if nonce == "" {
		return false, ErrClaimMismatch
	}

	d.ensureInitialized()
	d.mu.Lock()
	defer d.mu.Unlock()

	if boundHost, used := d.nonces[nonce]; used {
		if boundHost != host {
			return false, ErrClaimMismatch
		}
		return false, ErrNonceUsed
	}

	d.nonces[nonce] = host
	d.hosts[host] = StateVerified
	d.chains[host] = nil
	d.evidence[host] = []string{
		"claim verified for host=" + host,
	}
	d.hostProviders[host] = ""
	return true, nil
}

// Score 根据别名快照给出风险级别。
func (d *DanglingAlias) Score(alias DanglingAlias) Level {
	switch alias.Status {
	case StateObserved, StateClaimed, StateVerified, StateSafe, StateUnknown:
		return LevelNone
	case StateCandidate:
		return LevelHigh
	case StateChainTooLong:
		return LevelMedium
	case StateCycle:
		return LevelLow
	default:
		return LevelNone
	}
}

// State 返回主机当前状态。
func (d *DanglingAlias) State(host string) HostState {
	host = strings.TrimSpace(host)
	if host == "" {
		return StateUnknown
	}
	d.ensureInitialized()
	d.mu.Lock()
	defer d.mu.Unlock()

	if state, ok := d.hosts[host]; ok {
		return state
	}
	return StateUnknown
}

// Probes 返回主机已使用的探测次数。
func (d *DanglingAlias) Probes(host string) int {
	host = strings.TrimSpace(host)
	if host == "" {
		return 0
	}
	d.ensureInitialized()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.probes[host]
}

// ChainDepth 返回 CNAME 链的跳数。
func (d *DanglingAlias) ChainDepth(chain []string) int {
	if len(chain) <= 1 {
		return 0
	}
	return len(chain) - 1
}

// HasCycle 判断 CNAME 链是否存在环或自引用。
func (d *DanglingAlias) HasCycle(chain []string) bool {
	seen := make(map[string]struct{}, len(chain))
	for _, hop := range chain {
		key := strings.ToLower(strings.TrimSpace(hop))
		if _, ok := seen[key]; ok {
			return true
		}
		seen[key] = struct{}{}
	}
	return false
}

// Providers 返回指纹库中的提供方，升序唯一。
func (d *DanglingAlias) Providers() []string {
	names := make([]string, 0, len(builtinFingerprints))
	for name := range builtinFingerprints {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Reset 清空主机状态、探测计数与 nonce 记录。
func (d *DanglingAlias) Reset() {
	d.ensureInitialized()
	d.mu.Lock()
	defer d.mu.Unlock()

	d.hosts = make(map[string]HostState)
	d.probes = make(map[string]int)
	d.chains = make(map[string][]string)
	d.nonces = make(map[string]string)
	d.evidence = make(map[string][]string)
	d.hostProviders = make(map[string]string)
}

// EvidenceFor 返回主机的观察证据副本。
func (d *DanglingAlias) EvidenceFor(host string) []string {
	host = strings.TrimSpace(host)
	if host == "" {
		return []string{}
	}
	d.ensureInitialized()
	d.mu.Lock()
	defer d.mu.Unlock()
	return cloneStrings(d.evidence[host])
}

// Summary 返回快照的单行摘要。
func (d *DanglingAlias) Summary(alias DanglingAlias) string {
	provider := alias.Provider
	if provider == "" {
		provider = "none"
	}
	level := alias.Level
	if level == "" {
		level = d.Score(alias)
	}
	depth := len(alias.Chain) - 1
	if depth < 0 {
		depth = 0
	}
	return fmt.Sprintf("host=%s status=%s level=%s depth=%d provider=%s",
		alias.Host, alias.Status, level, depth, provider)
}

func (d *DanglingAlias) classifyObservation(host string, chain []string, probe ProbeResult) (HostState, string, []string) {
	depth := len(chain) - 1
	evidence := observationEvidence(host, chain, probe, depth)

	if depth > d.cfg.MaxChain {
		evidence = append(evidence,
			"chain depth "+strconv.Itoa(depth)+" exceeds max "+strconv.Itoa(d.cfg.MaxChain),
		)
		return StateChainTooLong, "", evidence
	}
	if d.HasCycle(chain) {
		evidence = append(evidence, "cycle detected in chain")
		return StateCycle, "", evidence
	}

	provider := ""
	if matchedProvider, ok := matchProvider(probe); ok {
		provider = matchedProvider
		evidence = append(evidence, "provider fingerprint matched: "+provider)
	}

	switch d.Classify(probe) {
	case ClaimUnclaimed:
		evidence = append(evidence, "terminal appears unclaimed")
		return StateCandidate, provider, evidence
	case ClaimClaimed:
		evidence = append(evidence, "terminal appears claimed")
		return StateClaimed, provider, evidence
	default:
		evidence = append(evidence, "terminal claim state unknown")
		return StateObserved, provider, evidence
	}
}

func observationEvidence(host string, chain []string, probe ProbeResult, depth int) []string {
	evidence := []string{
		"host=" + host,
		"chain_depth=" + strconv.Itoa(depth),
		"probe_status=" + strconv.Itoa(probe.StatusCode),
	}
	for i, hop := range chain {
		evidence = append(evidence, "chain["+strconv.Itoa(i)+"]="+hop)
	}
	if probe.NXDomain {
		evidence = append(evidence, "probe_nxdomain=true")
	}
	if probe.Err != "" {
		evidence = append(evidence, "probe_error="+probe.Err)
	}
	return evidence
}

func matchProvider(probe ProbeResult) (string, bool) {
	names := make([]string, 0, len(builtinFingerprints))
	for name := range builtinFingerprints {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		for _, matcher := range builtinFingerprints[name] {
			if matcher.StatusCode != 0 && matcher.StatusCode != probe.StatusCode {
				continue
			}
			if matcher.BodyContains != "" &&
				!strings.Contains(strings.ToLower(probe.Body), strings.ToLower(matcher.BodyContains)) {
				continue
			}
			return matcher.Provider, true
		}
	}
	return "", false
}

func isNXDomainError(errText string) bool {
	lower := strings.ToLower(strings.TrimSpace(errText))
	return strings.Contains(lower, "nxdomain") || strings.Contains(lower, "no such host")
}

func stateRank(state HostState) int {
	switch state {
	case StateObserved:
		return 1
	case StateCycle, StateClaimed:
		return 2
	case StateChainTooLong:
		return 3
	case StateCandidate, StateSafe:
		return 4
	case StateVerified:
		return 5
	default:
		return 0
	}
}

func (d *DanglingAlias) ensureInitialized() {
	if d.mu == nil {
		d.mu = &sync.Mutex{}
	}
	if d.hosts == nil {
		d.hosts = make(map[string]HostState)
	}
	if d.probes == nil {
		d.probes = make(map[string]int)
	}
	if d.chains == nil {
		d.chains = make(map[string][]string)
	}
	if d.nonces == nil {
		d.nonces = make(map[string]string)
	}
	if d.evidence == nil {
		d.evidence = make(map[string][]string)
	}
	if d.hostProviders == nil {
		d.hostProviders = make(map[string]string)
	}
	if d.cfg.MaxProbes <= 0 {
		d.cfg.MaxProbes = defaultMaxProbes
	}
	if d.cfg.MaxChain <= 0 {
		d.cfg.MaxChain = defaultMaxChain
	}
}

func cloneStrings(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	result := make([]string, len(values))
	copy(result, values)
	return result
}

func cloneMatchers(matchers []Matcher) []Matcher {
	if len(matchers) == 0 {
		return []Matcher{}
	}
	result := make([]Matcher, len(matchers))
	copy(result, matchers)
	return result
}
