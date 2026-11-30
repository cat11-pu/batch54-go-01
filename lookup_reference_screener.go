package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	// ErrEmptyName 查找名为空。
	ErrEmptyName = errors.New("empty name")
	// ErrNameTooLong 查找名超过长度上限。
	ErrNameTooLong = errors.New("name too long")
	// ErrSchemeNotAllowed 协议不在允许范围内。
	ErrSchemeNotAllowed = errors.New("scheme not allowed")
	// ErrHostNotAllowed 主机与端口不在白名单内。
	ErrHostNotAllowed = errors.New("host not allowed")
	// ErrInvalidHost 登记的主机为空。
	ErrInvalidHost = errors.New("invalid host")
	// ErrInvalidPort 登记的端口越界。
	ErrInvalidPort = errors.New("invalid port")
	// ErrRemoteFactory 携带远程类加载属性。
	ErrRemoteFactory = errors.New("remote class factory not allowed")
	// ErrNestedExpression 携带嵌套表达式。
	ErrNestedExpression = errors.New("nested expression")
)

// Scheme 是目录查找协议。
type Scheme string

const (
	SchemeLDAP  Scheme = "ldap"
	SchemeLDAPS Scheme = "ldaps"
)

// LookupRef 是一次通过筛查的目录查找引用。
type LookupRef struct {
	Scheme Scheme
	Host   string
	Port   int
	Name   string
	Raw    string
}

// ScreenRecord 是一条筛查审计记录。
type ScreenRecord struct {
	Raw     string
	Scheme  Scheme
	Host    string
	Allowed bool
	Reason  string
}

type allowEntry struct {
	host string
	port int
}

// Screener 在把名字交给目录服务之前做本地裁决。
type Screener struct {
	hosts []allowEntry
	audit []ScreenRecord
}

// NewScreener 创建一个空白名单、空审计的筛查器。
func NewScreener() *Screener { return &Screener{} }

// Screen 裁决一个用户可控的查找名，并记录审计。
func (s *Screener) Screen(raw string) (LookupRef, error) { return LookupRef{}, errNotImplemented }

// ParseScheme 拆出协议与分隔符之后的剩余串。
func (s *Screener) ParseScheme(raw string) (Scheme, string, error) {
	return "", "", errNotImplemented
}

// AllowHost 把主机与端口登记进白名单。
func (s *Screener) AllowHost(host string, port int) error { return errNotImplemented }

// RejectAttributes 检查名字里是否带远程类加载属性。
func (s *Screener) RejectAttributes(name string) error { return errNotImplemented }

// ExpandNested 展开名字里的嵌套表达式并给出判定。
func (s *Screener) ExpandNested(raw string) (string, error) { return "", errNotImplemented }

// Audit 按发生顺序返回审计记录副本。
func (s *Screener) Audit() []ScreenRecord { return nil }

// AllowedHosts 返回 host:port 形式的升序白名单副本。
func (s *Screener) AllowedHosts() []string { return nil }

// Len 返回审计记录条数。
func (s *Screener) Len() int { return 0 }

// ResetAudit 清空审计记录。
func (s *Screener) ResetAudit() {}

// String 返回可回填到目录查询里的引用文本。
func (l LookupRef) String() string { return "" }

// String 返回协议的文本形式。
func (sc Scheme) String() string { return "" }
