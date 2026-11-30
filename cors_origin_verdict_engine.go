package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidOrigin   = errors.New("invalid origin")
	ErrInvalidPattern  = errors.New("invalid pattern")
	ErrInvalidCapacity = errors.New("invalid capacity")
)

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

// VerdictCache 是容量固定的裁决缓存。
type VerdictCache struct {
	capacity int
}

// Evaluate 对一次请求的来源给出裁决。
func Evaluate(origin string, cfg OriginPolicy, credentials bool) (OriginVerdict, error) {
	return OriginVerdict{}, errNotImplemented
}

// MatchExact 判断来源是否与允许项精确匹配。
func MatchExact(origin, allowed string) bool { return false }

// MatchSubdomain 判断来源是否命中通配子域模式。
func MatchSubdomain(origin, pattern string) bool { return false }

// VaryRequired 判断裁决是否要求 Vary: Origin。
func VaryRequired(v OriginVerdict) bool { return false }

// Deny 构造一个拒绝裁决。
func Deny(reason string) OriginVerdict { return OriginVerdict{} }

// Allow 构造一个允许裁决。
func Allow(origin string) OriginVerdict { return OriginVerdict{} }

// ParseOrigin 解析并归一化来源。
func ParseOrigin(raw string) (OriginParts, error) { return OriginParts{}, errNotImplemented }

// NormalizeHost 归一化主机名。
func NormalizeHost(host string) string { return "" }

// Clone 深拷贝策略快照。
func (p OriginPolicy) Clone() OriginPolicy { return OriginPolicy{} }

// Explain 返回裁决说明的副本。
func (v OriginVerdict) Explain() []string { return nil }

// HeaderValue 返回 Access-Control-Allow-Origin 的值。
func (v OriginVerdict) HeaderValue() string { return "" }

// NewVerdictCache 创建容量受限的裁决缓存。
func NewVerdictCache(capacity int) *VerdictCache { return &VerdictCache{capacity: capacity} }

// Get 读取缓存中的裁决。
func (c *VerdictCache) Get(origin string) (OriginVerdict, bool) { return OriginVerdict{}, false }

// Put 写入裁决并报告是否发生淘汰。
func (c *VerdictCache) Put(origin string, v OriginVerdict) bool { return false }

// Size 返回当前缓存条目数。
func (c *VerdictCache) Size() int { return 0 }
