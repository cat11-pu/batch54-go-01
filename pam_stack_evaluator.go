package task

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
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
	return r.Status == ResultOK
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
	mu        sync.Mutex
	rules     []PamRule
	sections  []string
	bySection map[string][]int
	trace     []Step
	depth     int
	jump      string
	scope     []string
}

// maxIncludeDepth 是 substack/include 递归的深度上限。
const maxIncludeDepth = 8

// NewStack 用给定规则创建认证栈。
func NewStack(rules []PamRule) *Stack {
	cp := make([]PamRule, len(rules))
	for i, r := range rules {
		r.Args = append([]string(nil), r.Args...)
		cp[i] = r
	}
	s := &Stack{rules: cp, bySection: make(map[string][]int)}
	for i, r := range cp {
		if _, ok := s.bySection[r.Section]; !ok {
			s.sections = append(s.sections, r.Section)
		}
		s.bySection[r.Section] = append(s.bySection[r.Section], i)
	}
	return s
}

func isControlKind(tok string) bool {
	switch ControlKind(tok) {
	case ControlRequired, ControlRequisite, ControlSufficient,
		ControlOptional, ControlSubstack, ControlInclude:
		return true
	}
	return false
}

// ParseStack 把配置文本解析为认证栈。
func ParseStack(text string) (*Stack, error) {
	var rules []PamRule
	current := "auth"
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") || len(line) < 3 {
				return nil, fmt.Errorf("malformed section header: %q", raw)
			}
			name := strings.TrimSpace(line[1 : len(line)-1])
			if name == "" {
				return nil, fmt.Errorf("malformed section header: %q", raw)
			}
			current = name
			continue
		}
		fields := strings.Fields(line)
		section := current
		idx := 0
		if !isControlKind(fields[0]) {
			section = fields[0]
			idx = 1
		}
		if len(fields) < idx+2 {
			return nil, fmt.Errorf("malformed rule line: %q", raw)
		}
		if !isControlKind(fields[idx]) {
			return nil, ErrUnknownControl
		}
		rules = append(rules, PamRule{
			Section: section,
			Control: ControlKind(fields[idx]),
			Module:  fields[idx+1],
			Args:    append([]string(nil), fields[idx+2:]...),
		})
	}
	if len(rules) == 0 {
		return nil, ErrEmptyStack
	}
	return NewStack(rules), nil
}

// runState 携带一次栈执行的请求上下文与模块表。
type runState struct {
	ctx  AuthCtx
	mods ModuleSet
}

// Run 按顺序执行认证栈并返回结果。
func (s *Stack) Run(ctx AuthCtx, mods ModuleSet) (Result, error) {
	s.mu.Lock()
	s.trace = nil
	s.depth = 0
	s.scope = nil
	entry := s.jump
	s.jump = ""
	s.mu.Unlock()

	if entry == "" {
		entry = "auth"
		if _, ok := s.bySection[entry]; !ok && len(s.sections) > 0 {
			entry = s.sections[0]
		}
	}
	if _, ok := s.bySection[entry]; !ok {
		return Result{Status: ResultFail}, ErrUnknownSection
	}
	rs := &runState{ctx: ctx, mods: mods}
	status, failed, err := s.evalSection(rs, entry, 0)
	if err != nil {
		return Result{Status: ResultFail, FailedModule: failed}, err
	}
	return Result{Status: status, FailedModule: failed}, nil
}

// evalSection 执行指定段内的规则，返回聚合结果与首个失败模块。
func (s *Stack) evalSection(rs *runState, section string, depth int) (ResultStatus, string, error) {
	s.recordDepth(depth)
	if depth > maxIncludeDepth {
		return ResultFail, "", ErrIncludeTooDeep
	}
	failed := ""
	for _, idx := range s.bySection[section] {
		rule := s.rules[idx]
		switch rule.Control {
		case ControlRequired, ControlRequisite, ControlSufficient, ControlOptional:
			fn, ok := rs.mods[rule.Module]
			if !ok {
				s.appendTrace(Step{Section: section, Module: rule.Module, Control: rule.Control, Status: "fail"})
				return ResultFail, rule.Module, ErrUnknownModule
			}
			modErr := fn(rs.ctx)
			status := "ok"
			if modErr != nil {
				status = "fail"
			}
			s.appendTrace(Step{Section: section, Module: rule.Module, Control: rule.Control, Status: status})
			if modErr == nil {
				if rule.Control == ControlSufficient && failed == "" {
					return ResultOK, "", nil
				}
				continue
			}
			switch rule.Control {
			case ControlRequired:
				if failed == "" {
					failed = rule.Module
				}
			case ControlRequisite:
				return ResultFail, rule.Module, nil
			}
		case ControlSubstack, ControlInclude:
			if _, ok := s.bySection[rule.Module]; !ok {
				s.appendTrace(Step{Section: section, Module: rule.Module, Control: rule.Control, Status: "fail"})
				return ResultFail, rule.Module, ErrUnknownSection
			}
			s.pushScope(rule.Module)
			sub, subFailed, err := s.evalSection(rs, rule.Module, depth+1)
			s.popScope()
			if err != nil {
				s.appendTrace(Step{Section: section, Module: rule.Module, Control: rule.Control, Status: "fail"})
				return ResultFail, subFailed, err
			}
			status := "ok"
			if sub == ResultFail {
				status = "fail"
			}
			s.appendTrace(Step{Section: section, Module: rule.Module, Control: rule.Control, Status: status})
			if sub == ResultFail && failed == "" {
				failed = subFailed
				if failed == "" {
					failed = rule.Module
				}
			}
		}
	}
	if failed != "" {
		return ResultFail, failed, nil
	}
	return ResultOK, "", nil
}

func (s *Stack) appendTrace(st Step) {
	s.mu.Lock()
	s.trace = append(s.trace, st)
	s.mu.Unlock()
}

func (s *Stack) recordDepth(d int) {
	s.mu.Lock()
	if d > s.depth {
		s.depth = d
	}
	s.mu.Unlock()
}

func (s *Stack) pushScope(section string) {
	s.mu.Lock()
	s.scope = append(s.scope, section)
	s.mu.Unlock()
}

func (s *Stack) popScope() {
	s.mu.Lock()
	if n := len(s.scope); n > 0 {
		s.scope = s.scope[:n-1]
	}
	s.mu.Unlock()
}

// Control 返回指定控制标志的规范描述。
func (s *Stack) Control(kind ControlKind) (Control, error) {
	switch kind {
	case ControlRequired, ControlRequisite, ControlSufficient,
		ControlOptional, ControlSubstack, ControlInclude:
		return Control{Kind: kind, Target: string(kind)}, nil
	}
	return Control{}, ErrUnknownControl
}

// Jump 指定下一次执行的入口段。
func (s *Stack) Jump(section string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bySection[section]; !ok {
		return ErrUnknownSection
	}
	if n := len(s.scope); n > 0 {
		if !s.reachableLocked(s.scope[n-1], section) {
			return ErrJumpOutOfScope
		}
	}
	s.jump = section
	return nil
}

// reachableLocked 判断 target 是否在 root 子栈自身的段集合内。
func (s *Stack) reachableLocked(root, target string) bool {
	seen := map[string]bool{root: true}
	queue := []string{root}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, idx := range s.bySection[cur] {
			rule := s.rules[idx]
			if rule.Control != ControlSubstack && rule.Control != ControlInclude {
				continue
			}
			if !seen[rule.Module] {
				seen[rule.Module] = true
				queue = append(queue, rule.Module)
			}
		}
	}
	return seen[target]
}

// Reset 清空执行记录与运行期状态。
func (s *Stack) Reset() error {
	s.mu.Lock()
	s.trace = nil
	s.depth = 0
	s.jump = ""
	s.scope = nil
	s.mu.Unlock()
	return nil
}

// Trace 返回按调用顺序排列的执行记录。
func (s *Stack) Trace() []Step {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Step(nil), s.trace...)
}

// Depth 返回当前（或最近一次执行达到的）include 深度。
func (s *Stack) Depth() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.depth
}

// Rules 返回按配置顺序排列的规则副本。
func (s *Stack) Rules() []PamRule {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]PamRule, len(s.rules))
	for i, r := range s.rules {
		r.Args = append([]string(nil), r.Args...)
		out[i] = r
	}
	return out
}

// Len 返回规则条数。
func (s *Stack) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.rules)
}

// Sections 返回配置中出现的段名，按首次出现顺序。
func (s *Stack) Sections() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.sections...)
}
