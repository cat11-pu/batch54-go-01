package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	// ErrInvalidEntry 入口缺少类型或方法。
	ErrInvalidEntry = errors.New("invalid entry")
	// ErrInvalidGadget 调用边缺少起点或终点。
	ErrInvalidGadget = errors.New("invalid gadget")
	// ErrInvalidSink 危险汇点缺少必要字段。
	ErrInvalidSink = errors.New("invalid sink")
	// ErrInvalidDepth 最大链深不是正整数。
	ErrInvalidDepth = errors.New("invalid max depth")
)

// Level 表示链抵达汇点后的风险等级。
type Level int

const (
	LevelLow Level = iota
	LevelMedium
	LevelHigh
	LevelCritical
)

// GadgetHop 是图上的一个节点：接收者类型、方法与方法签名。
type GadgetHop struct {
	Type      string
	Method    string
	Signature string
}

// Entry 是一个反序列化入口节点。
type Entry struct {
	Hop GadgetHop
}

// Gadget 是一条从 From 到 To 的调用边。
type Gadget struct {
	From GadgetHop
	To   GadgetHop
}

// Sink 是一个危险汇点，Kind 取 exec、file_write、reflect_call 等。
type Sink struct {
	Hop  GadgetHop
	Kind string
}

// Chain 是一条从入口抵达汇点的调用链。
type Chain struct {
	Entry GadgetHop
	Hops  []GadgetHop
	Sink  Sink
}

// Graph 是构建后不可变的类型方法图。
type Graph struct {
	entries []Entry
	gadgets []Gadget
	sinks   []Sink
}

// BuildGraph 校验输入并构建不可变图。
func BuildGraph(entries []Entry, gadgets []Gadget, sinks []Sink) (*Graph, error) {
	return nil, errNotImplemented
}

// FindChains 在给定最大链深内枚举入口到汇点的链。
func (g *Graph) FindChains(maxDepth int) ([]Chain, error) { return nil, errNotImplemented }

// Partial 报告最近一次枚举是否因预算截断。
func (g *Graph) Partial() bool { return false }

// NodeCount 返回去重后的节点数。
func (g *Graph) NodeCount() int { return 0 }

// EdgeCount 返回去重后的边数。
func (g *Graph) EdgeCount() int { return 0 }

// Entries 返回入口的副本。
func (g *Graph) Entries() []Entry { return nil }

// Sinks 返回汇点的副本。
func (g *Graph) Sinks() []Sink { return nil }

// Witness 返回一条链的最小跳序列副本。
func Witness(chain Chain) []GadgetHop { return nil }

// Severity 按汇点类别给出风险等级。
func Severity(chain Chain) Level { return LevelLow }

// Dedup 按入口与汇点去重，保留最短链。
func Dedup(chains []Chain) []Chain { return nil }

// String 返回等级的文本形式。
func (l Level) String() string { return "" }
