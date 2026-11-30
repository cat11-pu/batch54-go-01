package task

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
)

var (
	ErrInvalidDocument    = errors.New("invalid document")
	ErrUnknownField       = errors.New("unknown field")
	ErrOperatorNotAllowed = errors.New("operator not allowed")
	ErrTypeConfusion      = errors.New("type confusion")
	ErrNodeBudget         = errors.New("node budget exceeded")
	ErrDepthExceeded      = errors.New("depth exceeded")
	ErrDottedConflict     = errors.New("dotted key conflict")
)

const (
	DefaultNodeBudget = 256
	DefaultMaxDepth   = 8
)

// FieldSpec 是 schema 里一个字段的声明。
type FieldSpec struct {
	Kind string
	Ops  []string
}

func (f FieldSpec) Allows(op string) bool {
	for _, allowed := range f.Ops {
		if allowed == op {
			return true
		}
	}
	return false
}

// Schema 是只读字段表。
type Schema struct {
	Fields map[string]FieldSpec
}

// Clause 是一条归一化后的过滤条件。
type Clause struct {
	Path  string
	Op    string
	Value string
}

func (c Clause) String() string {
	return fmt.Sprintf("%s %s %s", c.Path, c.Op, c.Value)
}

// QueryField 是筛查通过的过滤条件集合。
type QueryField struct {
	Clauses []Clause
}

func (q QueryField) Paths() []string {
	paths := make([]string, len(q.Clauses))
	for i, clause := range q.Clauses {
		paths[i] = clause.Path
	}
	return paths
}

func (q QueryField) String() string {
	parts := make([]string, len(q.Clauses))
	for i, clause := range q.Clauses {
		parts[i] = clause.String()
	}
	return strings.Join(parts, ", ")
}

// ScreenConfig 持有预算与深度上限。
type ScreenConfig struct {
	NodeBudget int
	MaxDepth   int
}

// Option 修改筛查配置。
type Option func(*ScreenConfig)

func Budget(n int) Option {
	return func(cfg *ScreenConfig) {
		cfg.NodeBudget = n
	}
}

func MaxDepth(n int) Option {
	return func(cfg *ScreenConfig) {
		cfg.MaxDepth = n
	}
}

// Screener 持有 schema 快照与最近一次检查记录。
type Screener struct {
	schema map[string]FieldSpec
	config ScreenConfig

	mu      sync.RWMutex
	explain []string
}

func NewScreener(schema Schema, opts ...Option) *Screener {
	cfg := ScreenConfig{
		NodeBudget: DefaultNodeBudget,
		MaxDepth:   DefaultMaxDepth,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	return &Screener{
		schema:  snapshotSchema(schema),
		config:  cfg,
		explain: []string{},
	}
}

func snapshotSchema(schema Schema) map[string]FieldSpec {
	out := make(map[string]FieldSpec, len(schema.Fields))
	for field, spec := range schema.Fields {
		ops := append([]string(nil), spec.Ops...)
		out[field] = FieldSpec{Kind: spec.Kind, Ops: ops}
	}
	return out
}

func (s *Screener) Screen(doc map[string]any) (QueryField, error) {
	if doc == nil || len(doc) == 0 {
		s.setExplain(nil)
		return QueryField{}, ErrInvalidDocument
	}

	// Budget and depth are checked against the submitted document before any
	// schema work is performed. This also keeps oversized attacks from reaching
	// the more expensive expansion and validation passes.
	measure := screenMeasure{
		maxDepth: s.config.MaxDepth,
		maxNodes: s.config.NodeBudget,
	}
	if err := measure.checkValue(doc, 1); err != nil {
		s.setExplain(nil)
		return QueryField{}, err
	}

	// Dotted keys are first expanded to detect ambiguous or conflicting input.
	// Validation then walks the original keys so paths, errors and node counts
	// continue to describe the document the caller submitted.
	expanded, err := s.expandDotted(doc)
	if err != nil {
		s.setExplain(nil)
		return QueryField{}, err
	}
	if err := checkDepthOnly(expanded, 1, s.config.MaxDepth); err != nil {
		s.setExplain(nil)
		return QueryField{}, err
	}

	state := screenState{
		schema:   s.schema,
		maxDepth: s.config.MaxDepth,
		explain:  make([]string, 0),
	}
	if err := state.screenMap(doc, "", "", 1); err != nil {
		s.setExplain(state.explain)
		return QueryField{}, err
	}

	sort.Slice(state.clauses, func(i, j int) bool {
		if state.clauses[i].Path != state.clauses[j].Path {
			return state.clauses[i].Path < state.clauses[j].Path
		}
		return state.clauses[i].Op < state.clauses[j].Op
	})

	s.setExplain(state.explain)
	return QueryField{Clauses: state.clauses}, nil
}

func (s *Screener) AllowedOp(field, op string) bool {
	spec, ok := s.schema[field]
	return ok && spec.Allows(op)
}

func (s *Screener) CheckType(field string, v any) error {
	spec, ok := s.schema[field]
	if !ok {
		return ErrUnknownField
	}

	switch spec.Kind {
	case "string":
		if _, ok := v.(string); ok {
			return nil
		}
	case "int":
		switch n := v.(type) {
		case int:
			return nil
		case int64:
			return nil
		case float64:
			if !math.IsNaN(n) && !math.IsInf(n, 0) && n == math.Trunc(n) {
				return nil
			}
		}
	case "bool":
		if _, ok := v.(bool); ok {
			return nil
		}
	case "object":
		if _, ok := v.(map[string]any); ok {
			return nil
		}
	default:
		return ErrTypeConfusion
	}
	return ErrTypeConfusion
}

func (s *Screener) ExpandDotted(doc map[string]any) (map[string]any, error) {
	if doc == nil || len(doc) == 0 {
		return nil, ErrInvalidDocument
	}
	return s.expandDotted(doc)
}

func (s *Screener) Explain() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.explain...)
}

func (s *Screener) Reset() {
	s.mu.Lock()
	s.explain = nil
	s.mu.Unlock()
}

func (s *Screener) setExplain(paths []string) {
	s.mu.Lock()
	if paths == nil {
		s.explain = nil
	} else {
		s.explain = append([]string(nil), paths...)
	}
	s.mu.Unlock()
}

type screenMeasure struct {
	nodes    int
	maxNodes int
	maxDepth int
}

func (m *screenMeasure) checkValue(v any, depth int) error {
	switch value := v.(type) {
	case map[string]any:
		if depth > m.maxDepth {
			return ErrDepthExceeded
		}
		for _, key := range sortedKeys(value) {
			m.nodes++
			if m.nodes > m.maxNodes {
				return ErrNodeBudget
			}
			if err := m.checkValue(value[key], depth+1); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range value {
			if err := m.checkValue(item, depth); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkDepthOnly(v any, depth, maxDepth int) error {
	switch value := v.(type) {
	case map[string]any:
		if depth > maxDepth {
			return ErrDepthExceeded
		}
		for _, child := range value {
			if err := checkDepthOnly(child, depth+1, maxDepth); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			if err := checkDepthOnly(child, depth, maxDepth); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Screener) expandDotted(doc map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(doc))
	for _, key := range sortedKeys(doc) {
		parts := strings.Split(key, ".")
		for _, part := range parts {
			if part == "" {
				return nil, ErrDottedConflict
			}
		}

		value, err := expandDottedValue(doc[key])
		if err != nil {
			return nil, err
		}
		if err := insertDotted(out, parts, value); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func expandDottedValue(v any) (any, error) {
	switch value := v.(type) {
	case map[string]any:
		return expandDottedMap(value)
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			expanded, err := expandDottedValue(item)
			if err != nil {
				return nil, err
			}
			out[i] = expanded
		}
		return out, nil
	default:
		return v, nil
	}
}

func expandDottedMap(doc map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(doc))
	for _, key := range sortedKeys(doc) {
		parts := strings.Split(key, ".")
		for _, part := range parts {
			if part == "" {
				return nil, ErrDottedConflict
			}
		}
		value, err := expandDottedValue(doc[key])
		if err != nil {
			return nil, err
		}
		if err := insertDotted(out, parts, value); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func insertDotted(dst map[string]any, parts []string, value any) error {
	current := dst
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part]
		if !ok {
			child := make(map[string]any)
			current[part] = child
			current = child
			continue
		}
		child, ok := next.(map[string]any)
		if !ok {
			return ErrDottedConflict
		}
		current = child
	}

	leaf := parts[len(parts)-1]
	if _, exists := current[leaf]; exists {
		return ErrDottedConflict
	}
	current[leaf] = value
	return nil
}

type screenState struct {
	schema   map[string]FieldSpec
	maxDepth int
	explain  []string
	clauses  []Clause
}

func (st *screenState) screenMap(doc map[string]any, displayPrefix, schemaPrefix string, depth int) error {
	if depth > st.maxDepth {
		return ErrDepthExceeded
	}
	if len(doc) == 0 {
		return ErrInvalidDocument
	}

	for _, key := range sortedKeys(doc) {
		displayPath := joinPath(displayPrefix, key)
		schemaPath := joinPath(schemaPrefix, key)
		st.explain = append(st.explain, displayPath)

		if strings.HasPrefix(key, "$") {
			if key == "$and" || key == "$or" {
				if err := st.screenLogic(key, displayPath, schemaPrefix, doc[key], depth); err != nil {
					return err
				}
				continue
			}
			if key == "$not" || key == "$nor" {
				return ErrInvalidDocument
			}
			return ErrOperatorNotAllowed
		}

		spec, exact := st.schema[schemaPath]
		if exact {
			if err := st.screenField(displayPath, schemaPath, spec, doc[key], depth); err != nil {
				return err
			}
			continue
		}

		if st.hasDescendant(schemaPath) {
			child, ok := doc[key].(map[string]any)
			if !ok {
				return ErrInvalidDocument
			}
			if err := st.screenMap(child, displayPath, schemaPath, depth+1); err != nil {
				return err
			}
			continue
		}

		return ErrUnknownField
	}
	return nil
}

func (st *screenState) screenLogic(op, displayPath, schemaPrefix string, raw any, depth int) error {
	branches, ok := raw.([]any)
	if !ok || len(branches) == 0 {
		return ErrInvalidDocument
	}

	for i, branch := range branches {
		doc, ok := branch.(map[string]any)
		if !ok || len(doc) == 0 {
			return ErrInvalidDocument
		}
		branchPath := fmt.Sprintf("%s[%d]", displayPath, i)
		if err := st.screenMap(doc, branchPath, schemaPrefix, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (st *screenState) screenField(displayPath, schemaPath string, spec FieldSpec, value any, depth int) error {
	switch v := value.(type) {
	case map[string]any:
		if len(v) == 0 {
			return ErrInvalidDocument
		}

		// A map value on a scalar field is an operator object only when that
		// field has declared operators. Otherwise it is just an object where a
		// scalar is required and must not reach storage as a loose comparison.
		if len(spec.Ops) == 0 && spec.Kind != "object" {
			if hasCompositeRegex(v) || hasRegularExpressionObject(v) {
				return ErrInvalidDocument
			}
			return ErrTypeConfusion
		}

		if spec.Kind == "object" && !containsDollarKey(v) {
			if err := st.checkType(schemaPath, v); err != nil {
				return err
			}
			if err := st.scanLiteral(v, displayPath, depth+1); err != nil {
				return err
			}
			st.addEquality(displayPath, v)
			return nil
		}

		return st.screenOperators(displayPath, schemaPath, spec, v, depth+1)
	case []any:
		return st.checkType(schemaPath, v)
	default:
		if err := st.checkType(schemaPath, v); err != nil {
			return err
		}
		st.addEquality(displayPath, v)
		return nil
	}
}

func (st *screenState) screenOperators(displayPath, schemaPath string, spec FieldSpec, operators map[string]any, depth int) error {
	if depth > st.maxDepth {
		return ErrDepthExceeded
	}

	for _, op := range sortedKeys(operators) {
		opPath := displayPath + "." + op
		st.explain = append(st.explain, opPath)

		if !strings.HasPrefix(op, "$") {
			return ErrInvalidDocument
		}
		if op == "$regularExpression" {
			// Mongo's object-form regular expression is data, not a permitted
			// query operator.
			return ErrInvalidDocument
		}
		if op == "$not" || op == "$nor" {
			return ErrInvalidDocument
		}
		if !spec.Allows(op) {
			return ErrOperatorNotAllowed
		}

		value := operators[op]
		if op == "$regex" {
			switch value.(type) {
			case map[string]any, []any:
				return ErrInvalidDocument
			case string:
			default:
				return ErrTypeConfusion
			}
			if err := st.checkType(schemaPath, value); err != nil {
				return err
			}
			st.addClause(displayPath, op, value)
			continue
		}

		if err := st.scanLiteral(value, opPath, depth+1); err != nil {
			return err
		}
		if err := st.checkType(schemaPath, value); err != nil {
			return err
		}
		st.addClause(displayPath, op, value)
	}
	return nil
}

func (st *screenState) scanLiteral(v any, path string, depth int) error {
	switch value := v.(type) {
	case map[string]any:
		if depth > st.maxDepth {
			return ErrDepthExceeded
		}
		for _, key := range sortedKeys(value) {
			keyPath := joinPath(path, key)
			st.explain = append(st.explain, keyPath)
			if key == "$regularExpression" || key == "$regex" {
				return ErrInvalidDocument
			}
			if strings.HasPrefix(key, "$") {
				return ErrOperatorNotAllowed
			}
			if err := st.scanLiteral(value[key], keyPath, depth+1); err != nil {
				return err
			}
		}
	case []any:
		for i, item := range value {
			itemPath := fmt.Sprintf("%s[%d]", path, i)
			if err := st.scanLiteral(item, itemPath, depth); err != nil {
				return err
			}
		}
	}
	return nil
}

func (st *screenState) checkType(path string, value any) error {
	spec, ok := st.schema[path]
	if !ok {
		return ErrUnknownField
	}

	switch spec.Kind {
	case "string":
		if _, ok := value.(string); ok {
			return nil
		}
	case "int":
		switch n := value.(type) {
		case int:
			return nil
		case int64:
			return nil
		case float64:
			if !math.IsNaN(n) && !math.IsInf(n, 0) && n == math.Trunc(n) {
				return nil
			}
		}
	case "bool":
		if _, ok := value.(bool); ok {
			return nil
		}
	case "object":
		if _, ok := value.(map[string]any); ok {
			return nil
		}
	}
	return ErrTypeConfusion
}

func (st *screenState) addEquality(path string, value any) {
	st.clauses = append(st.clauses, Clause{
		Path:  path,
		Op:    "$eq",
		Value: fmt.Sprint(value),
	})
}

func (st *screenState) addClause(path, op string, value any) {
	st.clauses = append(st.clauses, Clause{
		Path:  path,
		Op:    op,
		Value: fmt.Sprint(value),
	})
}

func (st *screenState) hasDescendant(path string) bool {
	prefix := path + "."
	for field := range st.schema {
		if strings.HasPrefix(field, prefix) {
			return true
		}
	}
	return false
}

func containsDollarKey(doc map[string]any) bool {
	for key := range doc {
		if strings.HasPrefix(key, "$") {
			return true
		}
	}
	return false
}

func hasCompositeRegex(doc map[string]any) bool {
	value, ok := doc["$regex"]
	if !ok {
		return false
	}
	switch value.(type) {
	case map[string]any, []any:
		return true
	default:
		return false
	}
}

func hasRegularExpressionObject(doc map[string]any) bool {
	for key := range doc {
		if key == "$regularExpression" {
			return true
		}
	}
	return false
}

func sortedKeys(doc map[string]any) []string {
	keys := make([]string, 0, len(doc))
	for key := range doc {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}
