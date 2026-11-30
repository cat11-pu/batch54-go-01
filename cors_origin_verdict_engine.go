package task

import (
	"container/list"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
)

var (
	ErrInvalidOrigin   = errors.New("invalid origin")
	ErrInvalidPattern  = errors.New("invalid pattern")
	ErrInvalidCapacity = errors.New("invalid capacity")
)

const defaultVerdictCacheCapacity = 1024

// OriginParts 是归一化后的来源组成。
type OriginParts struct {
	Scheme string
	Host   string
	Port   string
}

// OriginPolicy 是一个租户的允许来源快照。
type OriginPolicy struct {
	Tenant           string
	Allowed          []string
	AllowNull        bool
	AllowCredentials bool
}

// OriginVerdict 是一次来源裁决的结果。
type OriginVerdict struct {
	Origin           string
	Allowed          bool
	EchoOrigin       string
	AllowCredentials bool
	Vary             bool
	Reason           string
	Notes            []string
}

type verdictCacheEntry struct {
	key     string
	verdict OriginVerdict
}

// VerdictCache 是容量固定的裁决缓存。
type VerdictCache struct {
	mu       sync.RWMutex
	capacity int
	entries  map[string]*list.Element
	order    *list.List
}

// Evaluate 对一次请求的来源给出裁决。
func Evaluate(origin string, cfg OriginPolicy, credentials bool) (OriginVerdict, error) {
	cfg = cfg.Clone()
	raw := strings.TrimSpace(origin)

	if raw == "null" {
		if credentials || !cfg.AllowNull {
			return Deny("null_origin"), nil
		}
		return OriginVerdict{
			Origin:     "null",
			Allowed:    true,
			EchoOrigin: "null",
			Vary:       true,
			Notes:      []string{"null origin explicitly allowed without credentials"},
		}, nil
	}

	parts, err := ParseOrigin(raw)
	if err != nil {
		return OriginVerdict{}, ErrInvalidOrigin
	}
	normalized := formatOrigin(parts)

	exactMatch := false
	subdomainMatch := false
	hasWildcard := false
	for _, allowed := range cfg.Allowed {
		allowed = strings.TrimSpace(allowed)
		switch {
		case allowed == "*":
			hasWildcard = true
		case MatchExact(normalized, allowed):
			exactMatch = true
		case MatchSubdomain(normalized, allowed):
			subdomainMatch = true
		}
	}

	if exactMatch || subdomainMatch {
		reason := "exact_origin_allowed"
		if subdomainMatch && !exactMatch {
			reason = "subdomain_origin_allowed"
		}
		return OriginVerdict{
			Origin:           normalized,
			Allowed:          true,
			EchoOrigin:       normalized,
			AllowCredentials: credentials && cfg.AllowCredentials,
			Vary:             true,
			Notes:            []string{reason},
		}, nil
	}

	if hasWildcard {
		if credentials {
			return Deny("wildcard_with_credentials"), nil
		}
		return OriginVerdict{
			Origin:     normalized,
			Allowed:    true,
			EchoOrigin: "*",
			Vary:       false,
			Notes:      []string{"wildcard origin allowed without credentials"},
		}, nil
	}

	return Deny("origin_not_allowed"), nil
}

// MatchExact 判断来源是否与允许项精确匹配。
func MatchExact(origin, allowed string) bool {
	originParts, err := ParseOrigin(origin)
	if err != nil {
		return false
	}
	allowedParts, err := ParseOrigin(allowed)
	if err != nil {
		return false
	}
	return originParts == allowedParts
}

// MatchSubdomain 判断来源是否命中通配子域模式。
func MatchSubdomain(origin, pattern string) bool {
	originParts, err := ParseOrigin(origin)
	if err != nil {
		return false
	}

	suffix, ok := wildcardSuffix(pattern)
	if !ok {
		return false
	}

	host := originParts.Host
	return len(host) > len(suffix)+1 && strings.HasSuffix(host, "."+suffix)
}

// VaryRequired 判断裁决是否要求 Vary: Origin。
func VaryRequired(v OriginVerdict) bool {
	return v.Vary
}

// Deny 构造一个拒绝裁决。
func Deny(reason string) OriginVerdict {
	if reason == "" {
		reason = "origin_denied"
	}
	return OriginVerdict{
		Reason: reason,
		Vary:   true,
		Notes:  []string{reason},
	}
}

// Allow 构造一个允许裁决。
func Allow(origin string) OriginVerdict {
	return OriginVerdict{
		Origin:     origin,
		Allowed:    true,
		EchoOrigin: origin,
		Vary:       true,
		Notes:      []string{"origin allowed"},
	}
}

// ParseOrigin 解析并归一化来源。
func ParseOrigin(raw string) (OriginParts, error) {
	raw = strings.TrimSpace(raw)
	schemeEnd := strings.Index(raw, "://")
	if schemeEnd <= 0 {
		return OriginParts{}, ErrInvalidOrigin
	}

	scheme := raw[:schemeEnd]
	if !validScheme(scheme) {
		return OriginParts{}, ErrInvalidOrigin
	}

	authority := raw[schemeEnd+3:]
	if end := strings.IndexAny(authority, "/?#"); end >= 0 {
		authority = authority[:end]
	}
	if authority == "" || strings.ContainsAny(authority, " \t\r\n@") {
		return OriginParts{}, ErrInvalidOrigin
	}

	host, port, err := splitAuthority(authority)
	if err != nil || host == "" {
		return OriginParts{}, ErrInvalidOrigin
	}
	if strings.HasPrefix(authority, "[") {
		if net.ParseIP(host) == nil {
			return OriginParts{}, ErrInvalidOrigin
		}
	} else if !validHost(host) {
		return OriginParts{}, ErrInvalidOrigin
	}

	port, err = normalizePort(port)
	if err != nil {
		return OriginParts{}, ErrInvalidOrigin
	}

	return OriginParts{
		Scheme: strings.ToLower(scheme),
		Host:   NormalizeHost(host),
		Port:   port,
	}, nil
}

// NormalizeHost 归一化主机名。
func NormalizeHost(host string) string {
	return strings.ToLower(strings.TrimSpace(host))
}

// Clone 深拷贝策略快照。
func (p OriginPolicy) Clone() OriginPolicy {
	p.Allowed = append([]string(nil), p.Allowed...)
	return p
}

// Explain 返回裁决说明的副本。
func (v OriginVerdict) Explain() []string {
	return append([]string(nil), v.Notes...)
}

// HeaderValue 返回 Access-Control-Allow-Origin 的值。
func (v OriginVerdict) HeaderValue() string {
	if !v.Allowed {
		return ""
	}
	return v.EchoOrigin
}

// NewVerdictCache 创建容量受限的裁决缓存。
func NewVerdictCache(capacity int) *VerdictCache {
	if capacity <= 0 {
		capacity = defaultVerdictCacheCapacity
	}
	return &VerdictCache{
		capacity: capacity,
		entries:  make(map[string]*list.Element, capacity),
		order:    list.New(),
	}
}

// Get 读取缓存中的裁决。
func (c *VerdictCache) Get(origin string) (OriginVerdict, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	element, ok := c.entries[origin]
	if !ok {
		return OriginVerdict{}, false
	}
	return cloneVerdict(element.Value.(*verdictCacheEntry).verdict), true
}

// Put 写入裁决并报告是否发生淘汰。
func (c *VerdictCache) Put(origin string, v OriginVerdict) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initialize()

	if element, ok := c.entries[origin]; ok {
		element.Value.(*verdictCacheEntry).verdict = cloneVerdict(v)
		return false
	}

	evicted := false
	if c.order.Len() >= c.capacity {
		oldest := c.order.Front()
		if oldest != nil {
			entry := oldest.Value.(*verdictCacheEntry)
			delete(c.entries, entry.key)
			c.order.Remove(oldest)
			evicted = true
		}
	}

	entry := &verdictCacheEntry{key: origin, verdict: cloneVerdict(v)}
	c.entries[origin] = c.order.PushBack(entry)
	return evicted
}

// Size 返回当前缓存条目数。
func (c *VerdictCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

func (c *VerdictCache) initialize() {
	if c.capacity <= 0 {
		c.capacity = defaultVerdictCacheCapacity
	}
	if c.entries == nil {
		c.entries = make(map[string]*list.Element, c.capacity)
	}
	if c.order == nil {
		c.order = list.New()
	}
}

func validScheme(scheme string) bool {
	if scheme == "" {
		return false
	}
	for i, r := range scheme {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case i > 0 && r >= '0' && r <= '9':
		case i > 0 && (r == '+' || r == '-' || r == '.'):
		default:
			return false
		}
	}
	return true
}

func splitAuthority(authority string) (string, string, error) {
	if strings.HasPrefix(authority, "[") {
		closing := strings.IndexByte(authority, ']')
		if closing < 0 {
			return "", "", ErrInvalidOrigin
		}
		host := authority[1:closing]
		remainder := authority[closing+1:]
		if remainder == "" {
			return host, "", nil
		}
		if remainder[0] != ':' || strings.Contains(remainder[1:], ":") {
			return "", "", ErrInvalidOrigin
		}
		if remainder[1:] == "" {
			return "", "", ErrInvalidOrigin
		}
		return host, remainder[1:], nil
	}

	firstColon := strings.IndexByte(authority, ':')
	if firstColon < 0 {
		return authority, "", nil
	}
	if strings.IndexByte(authority[firstColon+1:], ':') >= 0 {
		return "", "", ErrInvalidOrigin
	}
	if firstColon == 0 || authority[firstColon+1:] == "" {
		return "", "", ErrInvalidOrigin
	}
	return authority[:firstColon], authority[firstColon+1:], nil
}

func validHost(host string) bool {
	if host == "" || host[0] == '.' {
		return false
	}
	if strings.HasSuffix(host, ".") {
		host = host[:len(host)-1]
	}
	if host == "" {
		return false
	}

	for _, label := range strings.Split(host, ".") {
		if label == "" {
			return false
		}
		for _, r := range label {
			switch {
			case r >= 'a' && r <= 'z':
			case r >= 'A' && r <= 'Z':
			case r >= '0' && r <= '9':
			case r == '-', r == '_':
			default:
				return false
			}
		}
	}
	return true
}

func normalizePort(port string) (string, error) {
	if port == "" {
		return "", nil
	}
	for _, r := range port {
		if r < '0' || r > '9' {
			return "", ErrInvalidOrigin
		}
	}
	value, err := strconv.Atoi(port)
	if err != nil || value > 65535 {
		return "", ErrInvalidOrigin
	}
	return strconv.Itoa(value), nil
}

func formatOrigin(parts OriginParts) string {
	host := parts.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if parts.Port == "" {
		return parts.Scheme + "://" + host
	}
	return parts.Scheme + "://" + host + ":" + parts.Port
}

func wildcardSuffix(pattern string) (string, bool) {
	pattern = strings.TrimSpace(pattern)
	if !strings.HasPrefix(pattern, "*.") {
		return "", false
	}
	suffix := pattern[2:]
	if suffix == "" || strings.ContainsAny(suffix, "*:/?#\\@[]") {
		return "", false
	}
	suffix = NormalizeHost(suffix)
	if strings.HasSuffix(suffix, ".") || !validHost(suffix) {
		return "", false
	}
	return suffix, true
}

func cloneVerdict(v OriginVerdict) OriginVerdict {
	v.Notes = append([]string(nil), v.Notes...)
	return v
}
