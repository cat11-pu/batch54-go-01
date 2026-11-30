package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	// ErrSyntax 表示 sudoers 文本存在无法解析的行。
	ErrSyntax = errors.New("syntax error")
	// ErrAliasCycle 表示别名之间相互引用形成环。
	ErrAliasCycle = errors.New("alias cycle detected")
	// ErrUnknownAlias 表示引用了未声明的别名。
	ErrUnknownAlias = errors.New("unknown alias")
)

// 裁决结果取值。
const (
	DecisionAllow = "allow"
	DecisionDeny  = "deny"
)

// TagSet 是命中规则携带的标签集合，标签名统一大写。
type TagSet map[string]bool

// Has 判断标签是否存在。
func (t TagSet) Has(name string) bool {
	return false
}

// Verdict 是一次提权请求的裁决结果。
type Verdict struct {
	Index    int
	Decision string
	Tags     TagSet
}

// Allowed 判断裁决是否为放行。
func (v Verdict) Allowed() bool {
	return false
}

// SudoRule 是解析后的一条有序规则。
type SudoRule struct {
	Index    int
	UserSpec []string
	HostSpec []string
	RunAs    string
	CmndSpec []string
	Tags     []string
	Raw      string
}

// Ruleset 保存有序规则与别名表。
type Ruleset struct {
	rules   []SudoRule
	aliases map[string][]string
}

// NewRuleset 创建空规则集。
func NewRuleset() *Ruleset {
	return &Ruleset{}
}

// Parse 把 sudoers 文本解析为规则集。
func Parse(text string) (*Ruleset, error) {
	return nil, errNotImplemented
}

// Match 按用户、主机、命令与参数裁决一次提权请求。
func (rs *Ruleset) Match(user, host, cmd string, args []string) (Verdict, error) {
	return Verdict{}, errNotImplemented
}

// Tags 返回裁决携带的标签集合。
func (rs *Ruleset) Tags(v Verdict) TagSet {
	return nil
}

// Rules 返回按声明顺序排列的规则副本。
func (rs *Ruleset) Rules() []SudoRule {
	return nil
}

// Aliases 返回声明的别名及其原始成员。
func (rs *Ruleset) Aliases() map[string][]string {
	return nil
}

// Alias 返回某个别名展开后的成员。
func (rs *Ruleset) Alias(name string) ([]string, bool) {
	return nil, false
}

// Resolve 按给定顺序解析别名，检测环与未声明引用。
func (rs *Ruleset) Resolve(order []string) error {
	return errNotImplemented
}

// Explain 生成裁决的可读说明。
func (rs *Ruleset) Explain(v Verdict) string {
	return ""
}

// Len 返回规则条数。
func (rs *Ruleset) Len() int {
	return 0
}
