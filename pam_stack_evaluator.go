package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	// ErrEmptyStack 表示配置中没有任何模块规则。
	ErrEmptyStack = errors.New("empty stack")
	// ErrUnknownControl 表示无法识别的控制标志。
	ErrUnknownControl = errors.New("unknown control")
	// ErrUnknownSection 表示引用了不存在的配置段。
	ErrUnknownSection = errors.New("unknown section")
	// ErrUnknownModule 表示执行时缺少模块实现。
	ErrUnknownModule = errors.New("unknown module")
	// ErrIncludeTooDeep 表示 include 递归超过深度上限。
	ErrIncludeTooDeep = errors.New("include depth exceeded")
	// ErrJumpOutOfScope 表示跳转目标不在当前作用域内。
	ErrJumpOutOfScope = errors.New("jump out of scope")
)

// ControlKind 是模块的控制标志。
type ControlKind string

// 控制标志取值。
const (
	ControlRequired   ControlKind = "required"
	ControlRequisite  ControlKind = "requisite"
	ControlSufficient ControlKind = "sufficient"
	ControlOptional   ControlKind = "optional"
	ControlSubstack   ControlKind = "substack"
	ControlInclude    ControlKind = "include"
)

// Control 是控制标志的规范描述。
type Control struct {
	Kind   ControlKind
	Target string
}

// PamRule 是配置段中的一条模块规则。
type PamRule struct {
	Section string
	Control ControlKind
	Module  string
	Args    []string
}

// AuthCtx 是一次认证请求的上下文。
type AuthCtx struct {
	User    string
	Service string
	TTY     string
}

// ModuleFunc 是单个认证模块的执行函数。
type ModuleFunc func(ctx AuthCtx) error

// ModuleSet 按模块名提供执行函数。
type ModuleSet map[string]ModuleFunc

// ResultStatus 是认证结果取值。
type ResultStatus string

// 认证结果取值。
const (
	ResultOK   ResultStatus = "ok"
	ResultFail ResultStatus = "fail"
)

// Result 是一次栈执行的结果。
type Result struct {
	Status       ResultStatus
	FailedModule string
}

// Passed 判断认证是否成功。
func (r Result) Passed() bool {
	return false
}

// Step 是一次模块调用的执行记录。
type Step struct {
	Section string
	Module  string
	Control ControlKind
	Status  string
}

// Stack 是按配置顺序组织的认证模块栈。
type Stack struct {
	rules []PamRule
	trace []Step
	depth int
	jump  string
}

// NewStack 用给定规则创建认证栈。
func NewStack(rules []PamRule) *Stack {
	return &Stack{}
}

// ParseStack 把配置文本解析为认证栈。
func ParseStack(text string) (*Stack, error) {
	return nil, errNotImplemented
}

// Run 按顺序执行认证栈并返回结果。
func (s *Stack) Run(ctx AuthCtx, mods ModuleSet) (Result, error) {
	return Result{}, errNotImplemented
}

// Control 返回指定控制标志的规范描述。
func (s *Stack) Control(kind ControlKind) (Control, error) {
	return Control{}, errNotImplemented
}

// Jump 指定下一次执行的入口段。
func (s *Stack) Jump(section string) error {
	return errNotImplemented
}

// Reset 清空执行记录与运行期状态。
func (s *Stack) Reset() error {
	return errNotImplemented
}

// Trace 返回按调用顺序排列的执行记录。
func (s *Stack) Trace() []Step {
	return nil
}

// Depth 返回当前（或最近一次执行达到的）include 深度。
func (s *Stack) Depth() int {
	return 0
}

// Rules 返回按配置顺序排列的规则副本。
func (s *Stack) Rules() []PamRule {
	return nil
}

// Len 返回规则条数。
func (s *Stack) Len() int {
	return 0
}

// Sections 返回配置中出现的段名，按首次出现顺序。
func (s *Stack) Sections() []string {
	return nil
}
