package task

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrEmptyDocument          = errors.New("empty document")
	ErrMalformedDocument      = errors.New("malformed document")
	ErrConflictingResponseKey = errors.New("conflicting response key")
	ErrUnknownFingerprint     = errors.New("unknown fingerprint")
	ErrAllowlistedOperation   = errors.New("operation allowlisted")
	ErrInvalidPolicy          = errors.New("invalid policy")
)

const (
	defaultCacheCapacity = 4096
	defaultDriftWindow   = 60 * time.Second
)

// OpFingerprint 是操作文档归一化后的指纹。
type OpFingerprint string

// Verdict 是白名单裁决结果。
type Verdict int

const (
	VerdictDeny Verdict = iota
	VerdictAllow
)

func (v Verdict) String() string {
	if v == VerdictAllow {
		return "allow"
	}
	return "deny"
}

// Policy 承载白名单、漂移窗口与缓存容量。
type Policy struct {
	Allowlist     []OpFingerprint
	DriftWindow   time.Duration
	DriftLimit    int
	CacheCapacity int
}

// Arg 是选择集里的一个参数。
type Arg struct {
	Name  string
	Value string
}

// Selection 是已解析的一个字段选择。
type Selection struct {
	Alias      string
	Name       string
	Args       []Arg
	Selections []Selection
}

// Canon 是压平后的一条规范化路径。
type Canon struct {
	Path  string
	Field string
	Args  []string
}

// Snapshot 是计数器与缓存状态的快照。
type Snapshot struct {
	Operations int
	CacheHits  int
	CacheSize  int
	Denied     int
	Drift      map[OpFingerprint]int
}

type driftWindow struct {
	signatures map[string]time.Time
}

// Guard 持有白名单快照、指纹缓存与漂移窗口。
type Guard struct {
	mu sync.Mutex

	policy   Policy
	capacity int
	window   time.Duration

	allow map[OpFingerprint]struct{}

	cache      map[OpFingerprint]*list.Element
	lru        *list.List
	known      map[OpFingerprint][]string
	operations int
	cacheHits  int
	denied     int

	drift map[OpFingerprint]*driftWindow
}

func NewGuard(policy Policy) *Guard {
	capacity := policy.CacheCapacity
	if capacity <= 0 {
		capacity = defaultCacheCapacity
	}
	window := policy.DriftWindow
	if window <= 0 {
		window = defaultDriftWindow
	}

	g := &Guard{
		policy:   policy,
		capacity: capacity,
		window:   window,
		allow:    make(map[OpFingerprint]struct{}, len(policy.Allowlist)),
		cache:    make(map[OpFingerprint]*list.Element),
		lru:      list.New(),
		known:    make(map[OpFingerprint][]string),
		drift:    make(map[OpFingerprint]*driftWindow),
	}
	for _, fp := range policy.Allowlist {
		g.allow[fp] = struct{}{}
	}
	return g
}

func (g *Guard) Fingerprint(doc []byte) (OpFingerprint, error) {
	tokens, err := lexDocument(doc)
	if err != nil {
		return "", err
	}
	if len(tokens) == 1 {
		return "", ErrEmptyDocument
	}

	p := &parser{tokens: tokens}
	parsed, err := p.parseDocument()
	if err != nil {
		return "", ErrMalformedDocument
	}
	fp, paths, err := fingerprintDocument(parsed)
	if err != nil {
		return "", err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if elem, ok := g.cache[fp]; ok {
		g.cacheHits++
		g.lru.MoveToFront(elem)
		return fp, nil
	}

	if _, seen := g.known[fp]; !seen {
		g.known[fp] = cloneStrings(paths)
		g.operations++
	}
	elem := g.lru.PushFront(fp)
	g.cache[fp] = elem
	for g.lru.Len() > g.capacity {
		oldest := g.lru.Back()
		if oldest == nil {
			break
		}
		oldFP := oldest.Value.(OpFingerprint)
		delete(g.cache, oldFP)
		g.lru.Remove(oldest)
	}
	return fp, nil
}

func (g *Guard) Normalize(sel []Selection) []Canon {
	return normalizeSelections(sel)
}

func (g *Guard) Allowed(fp OpFingerprint) Verdict {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.allow[fp]; ok {
		return VerdictAllow
	}
	g.denied++
	return VerdictDeny
}

func (g *Guard) RecordDrift(fp OpFingerprint, vars map[string]any) (bool, error) {
	signature, err := canonicalVariables(vars)
	if err != nil {
		return false, err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.allow[fp]; ok {
		return false, ErrAllowlistedOperation
	}

	now := time.Now()
	window := g.drift[fp]
	if window == nil {
		window = &driftWindow{signatures: make(map[string]time.Time)}
		g.drift[fp] = window
	}
	g.pruneDriftWindow(window, now)
	if _, ok := window.signatures[signature]; ok {
		window.signatures[signature] = now
		return false, nil
	}

	drifted := len(window.signatures) > 0
	window.signatures[signature] = now
	return drifted, nil
}

func (g *Guard) Explain(fp OpFingerprint) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return cloneStrings(g.known[fp])
}

func (g *Guard) ReplaceAllowlist(fps []OpFingerprint) error {
	next := make(map[OpFingerprint]struct{}, len(fps))
	for _, fp := range fps {
		next[fp] = struct{}{}
	}
	g.mu.Lock()
	g.allow = next
	g.policy.Allowlist = append([]OpFingerprint(nil), fps...)
	g.mu.Unlock()
	return nil
}

func (g *Guard) Allowlist() []OpFingerprint {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]OpFingerprint, 0, len(g.allow))
	for fp := range g.allow {
		out = append(out, fp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (g *Guard) ResetDrift(fp OpFingerprint) {
	g.mu.Lock()
	delete(g.drift, fp)
	g.mu.Unlock()
}

func (g *Guard) DriftCount(fp OpFingerprint) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	window := g.drift[fp]
	if window == nil {
		return 0
	}
	g.pruneDriftWindow(window, time.Now())
	if len(window.signatures) == 0 {
		delete(g.drift, fp)
		return 0
	}
	return len(window.signatures)
}

func (g *Guard) Stats() Snapshot {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now()
	drift := make(map[OpFingerprint]int)
	for fp, window := range g.drift {
		g.pruneDriftWindow(window, now)
		if len(window.signatures) == 0 {
			delete(g.drift, fp)
			continue
		}
		drift[fp] = len(window.signatures)
	}
	return Snapshot{
		Operations: g.operations,
		CacheHits:  g.cacheHits,
		CacheSize:  g.lru.Len(),
		Denied:     g.denied,
		Drift:      drift,
	}
}

func (g *Guard) pruneDriftWindow(window *driftWindow, now time.Time) {
	cutoff := now.Add(-g.window)
	for sig, seen := range window.signatures {
		if seen.Before(cutoff) {
			delete(window.signatures, sig)
		}
	}
}

func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return append([]string(nil), in...)
}

func canonicalVariables(vars map[string]any) (string, error) {
	if vars == nil {
		return "{}", nil
	}
	data, err := json.Marshal(vars)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func normalizeSelections(sel []Selection) []Canon {
	ordered := append([]Selection(nil), sel...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Name != ordered[j].Name {
			return ordered[i].Name < ordered[j].Name
		}
		left := strings.Join(normalizedArgs(ordered[i].Args), ",")
		right := strings.Join(normalizedArgs(ordered[j].Args), ",")
		return left < right
	})

	out := make([]Canon, 0)
	for _, item := range ordered {
		args := normalizedArgs(item.Args)
		segment := item.Name
		if len(args) > 0 {
			segment += "(" + strings.Join(args, ",") + ")"
		}
		out = append(out, Canon{
			Path:  segment,
			Field: item.Name,
			Args:  cloneStrings(args),
		})
		for _, child := range normalizeSelections(item.Selections) {
			out = append(out, Canon{
				Path:  segment + "." + child.Path,
				Field: child.Field,
				Args:  cloneStrings(child.Args),
			})
		}
	}
	return out
}

func normalizedArgs(args []Arg) []string {
	if len(args) == 0 {
		return nil
	}
	type renderedArg struct {
		name  string
		value string
	}
	rendered := make([]renderedArg, 0, len(args))
	for _, arg := range args {
		rendered = append(rendered, renderedArg{
			name:  arg.Name,
			value: normalizeArgValue(arg.Value),
		})
	}
	sort.SliceStable(rendered, func(i, j int) bool {
		if rendered[i].name != rendered[j].name {
			return rendered[i].name < rendered[j].name
		}
		return rendered[i].value < rendered[j].value
	})
	out := make([]string, 0, len(rendered))
	for _, arg := range rendered {
		out = append(out, arg.name+"="+arg.value)
	}
	return out
}

func normalizeArgValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "$" {
		return "$"
	}
	if strings.HasPrefix(value, "$") && isName(value[1:]) {
		return "$"
	}
	return value
}

func fingerprintDocument(doc *documentAST) (OpFingerprint, []string, error) {
	canonicalOps := make([]string, 0, len(doc.operations))
	allPaths := make([]string, 0)

	for _, op := range doc.operations {
		resolved, err := resolveSelectionSet(op.selections, doc.fragments, make(map[string]bool))
		if err != nil {
			return "", nil, err
		}
		canons := normalizeSelections(resolved)
		paths := make([]string, len(canons))
		for i, canon := range canons {
			paths[i] = canon.Path
		}

		var b strings.Builder
		writePart(&b, op.kind)
		for _, path := range paths {
			writePart(&b, path)
		}
		canonicalOps = append(canonicalOps, b.String())
		allPaths = append(allPaths, paths...)
	}

	sort.Strings(canonicalOps)
	h := sha256.New()
	for _, op := range canonicalOps {
		writePartHash(h, op)
	}
	sum := h.Sum(nil)
	return OpFingerprint(hex.EncodeToString(sum)), allPaths, nil
}

type hashWriter interface {
	Write([]byte) (int, error)
}

func writePart(b *strings.Builder, value string) {
	b.WriteString(strconv.Itoa(len(value)))
	b.WriteByte(':')
	b.WriteString(value)
}

func writePartHash(h hashWriter, value string) {
	_, _ = h.Write([]byte(strconv.Itoa(len(value))))
	_, _ = h.Write([]byte{':'})
	_, _ = h.Write([]byte(value))
}

func argsSignature(args []Arg) string {
	return strings.Join(normalizedArgs(args), ",")
}

func responseKey(sel Selection) string {
	if sel.Alias != "" {
		return sel.Alias
	}
	return sel.Name
}

func resolveSelectionSet(sels []*astSelection, fragments map[string]*fragmentAST, stack map[string]bool) ([]Selection, error) {
	resolved := make([]Selection, 0, len(sels))
	for _, sel := range sels {
		switch sel.kind {
		case astField:
			children, err := resolveSelectionSet(sel.selections, fragments, stack)
			if err != nil {
				return nil, err
			}
			resolved = append(resolved, Selection{
				Alias:      sel.alias,
				Name:       sel.name,
				Args:       append([]Arg(nil), sel.args...),
				Selections: children,
			})
		case astInlineFragment:
			children, err := resolveSelectionSet(sel.selections, fragments, stack)
			if err != nil {
				return nil, err
			}
			resolved = append(resolved, children...)
		case astFragmentSpread:
			fragment := fragments[sel.fragment]
			if fragment == nil {
				return nil, ErrMalformedDocument
			}
			if stack[sel.fragment] {
				return nil, ErrMalformedDocument
			}
			stack[sel.fragment] = true
			children, err := resolveSelectionSet(fragment.selections, fragments, stack)
			delete(stack, sel.fragment)
			if err != nil {
				return nil, err
			}
			resolved = append(resolved, children...)
		default:
			return nil, ErrMalformedDocument
		}
	}
	return mergeResolvedSelections(resolved)
}

func mergeResolvedSelections(sels []Selection) ([]Selection, error) {
	indexByKey := make(map[string]int, len(sels))
	out := make([]Selection, 0, len(sels))
	for _, sel := range sels {
		key := responseKey(sel)
		if index, ok := indexByKey[key]; ok {
			existing := &out[index]
			if existing.Name != sel.Name || argsSignature(existing.Args) != argsSignature(sel.Args) {
				return nil, ErrConflictingResponseKey
			}
			existing.Selections = append(existing.Selections, sel.Selections...)
			continue
		}
		indexByKey[key] = len(out)
		copied := Selection{
			Alias:      sel.Alias,
			Name:       sel.Name,
			Args:       append([]Arg(nil), sel.Args...),
			Selections: append([]Selection(nil), sel.Selections...),
		}
		out = append(out, copied)
	}
	for i := range out {
		children, err := mergeResolvedSelections(out[i].Selections)
		if err != nil {
			return nil, err
		}
		out[i].Selections = children
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Minimal GraphQL lexer/parser. Only the pieces needed to compute stable
// capability fingerprints are represented; validation metadata and execution
// details such as aliases, directives, type conditions and variable defaults
// are intentionally discarded after parsing.

type tokenKind int

const (
	tokenEOF tokenKind = iota
	tokenName
	tokenNumber
	tokenString
	tokenPunct
)

type token struct {
	kind tokenKind
	text string
}

func lexDocument(doc []byte) ([]token, error) {
	tokens := make([]token, 0, 32)
	i := 0
	if len(doc) >= 3 && doc[0] == 0xef && doc[1] == 0xbb && doc[2] == 0xbf {
		i = 3
	}
	for i < len(doc) {
		ch := doc[i]
		switch {
		case isWhitespace(ch) || ch == ',':
			i++
		case ch == '#':
			for i < len(doc) && doc[i] != '\n' && doc[i] != '\r' {
				i++
			}
		case ch == '.':
			if i+2 < len(doc) && doc[i+1] == '.' && doc[i+2] == '.' {
				tokens = append(tokens, token{kind: tokenPunct, text: "..."})
				i += 3
				continue
			}
			return nil, ErrMalformedDocument
		case isPunctuation(ch):
			tokens = append(tokens, token{kind: tokenPunct, text: string(ch)})
			i++
		case ch == '"':
			raw, next, err := scanString(doc, i)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, token{kind: tokenString, text: raw})
			i = next
		case ch == '-' || (ch >= '0' && ch <= '9'):
			start := i
			if doc[i] == '-' {
				i++
				if i >= len(doc) || doc[i] < '0' || doc[i] > '9' {
					return nil, ErrMalformedDocument
				}
			}
			for i < len(doc) && doc[i] >= '0' && doc[i] <= '9' {
				i++
			}
			if i < len(doc) && doc[i] == '.' {
				i++
				if i >= len(doc) || doc[i] < '0' || doc[i] > '9' {
					return nil, ErrMalformedDocument
				}
				for i < len(doc) && doc[i] >= '0' && doc[i] <= '9' {
					i++
				}
			}
			if i < len(doc) && (doc[i] == 'e' || doc[i] == 'E') {
				i++
				if i < len(doc) && (doc[i] == '+' || doc[i] == '-') {
					i++
				}
				if i >= len(doc) || doc[i] < '0' || doc[i] > '9' {
					return nil, ErrMalformedDocument
				}
				for i < len(doc) && doc[i] >= '0' && doc[i] <= '9' {
					i++
				}
			}
			tokens = append(tokens, token{kind: tokenNumber, text: string(doc[start:i])})
		case isNameStart(ch):
			start := i
			i++
			for i < len(doc) && isNameContinue(doc[i]) {
				i++
			}
			tokens = append(tokens, token{kind: tokenName, text: string(doc[start:i])})
		default:
			return nil, ErrMalformedDocument
		}
	}
	tokens = append(tokens, token{kind: tokenEOF})
	return tokens, nil
}

func scanString(doc []byte, start int) (string, int, error) {
	if start+2 < len(doc) && doc[start+1] == '"' && doc[start+2] == '"' {
		i := start + 3
		for i < len(doc) {
			if doc[i] == '\\' {
				i += 2
				continue
			}
			if i+2 < len(doc) && doc[i] == '"' && doc[i+1] == '"' && doc[i+2] == '"' {
				return string(doc[start : i+3]), i + 3, nil
			}
			i++
		}
		return "", 0, ErrMalformedDocument
	}

	i := start + 1
	for i < len(doc) {
		switch doc[i] {
		case '\\':
			i += 2
		case '"':
			return string(doc[start : i+1]), i + 1, nil
		case '\n', '\r':
			return "", 0, ErrMalformedDocument
		default:
			i++
		}
	}
	return "", 0, ErrMalformedDocument
}

func isWhitespace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r'
}

func isPunctuation(ch byte) bool {
	switch ch {
	case '!', '$', '&', '(', ')', ':', '=', '@', '[', ']', '{', '}', '|':
		return true
	default:
		return false
	}
}

func isNameStart(ch byte) bool {
	return ch == '_' || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
}

func isNameContinue(ch byte) bool {
	return isNameStart(ch) || (ch >= '0' && ch <= '9')
}

func isName(value string) bool {
	if value == "" || !isNameStart(value[0]) {
		return false
	}
	for i := 1; i < len(value); i++ {
		if !isNameContinue(value[i]) {
			return false
		}
	}
	return true
}

type astKind int

const (
	astField astKind = iota
	astFragmentSpread
	astInlineFragment
)

type astSelection struct {
	kind       astKind
	alias      string
	name       string
	args       []Arg
	selections []*astSelection
	fragment   string
}

type fragmentAST struct {
	name       string
	typeName   string
	selections []*astSelection
}

type operationAST struct {
	kind       string
	selections []*astSelection
}

type documentAST struct {
	operations []operationAST
	fragments  map[string]*fragmentAST
}

type parser struct {
	tokens []token
	pos    int
}

func (p *parser) peek() token {
	return p.tokens[p.pos]
}

func (p *parser) next() token {
	tok := p.tokens[p.pos]
	if tok.kind != tokenEOF {
		p.pos++
	}
	return tok
}

func (p *parser) peekPunct(value string) bool {
	tok := p.peek()
	return tok.kind == tokenPunct && tok.text == value
}

func (p *parser) consumePunct(value string) bool {
	if p.peekPunct(value) {
		p.next()
		return true
	}
	return false
}

func (p *parser) expectPunct(value string) error {
	if !p.consumePunct(value) {
		return ErrMalformedDocument
	}
	return nil
}

func (p *parser) peekName() (string, bool) {
	tok := p.peek()
	if tok.kind != tokenName {
		return "", false
	}
	return tok.text, true
}

func (p *parser) expectName() (string, error) {
	tok := p.peek()
	if tok.kind != tokenName {
		return "", ErrMalformedDocument
	}
	p.next()
	return tok.text, nil
}

func (p *parser) parseDocument() (*documentAST, error) {
	doc := &documentAST{fragments: make(map[string]*fragmentAST)}
	for p.peek().kind != tokenEOF {
		if p.peekPunct("{") {
			selections, err := p.parseSelectionSet()
			if err != nil {
				return nil, err
			}
			doc.operations = append(doc.operations, operationAST{kind: "query", selections: selections})
			continue
		}

		keyword, ok := p.peekName()
		if !ok {
			return nil, ErrMalformedDocument
		}
		p.next()
		switch keyword {
		case "query", "mutation", "subscription":
			operation, err := p.parseOperation(keyword)
			if err != nil {
				return nil, err
			}
			doc.operations = append(doc.operations, operation)
		case "fragment":
			fragment, err := p.parseFragment()
			if err != nil {
				return nil, err
			}
			if _, exists := doc.fragments[fragment.name]; exists {
				return nil, ErrMalformedDocument
			}
			doc.fragments[fragment.name] = fragment
		default:
			return nil, ErrMalformedDocument
		}
	}
	if len(doc.operations) == 0 {
		return nil, ErrMalformedDocument
	}
	return doc, nil
}

func (p *parser) parseOperation(kind string) (operationAST, error) {
	if _, ok := p.peekName(); ok {
		p.next()
	}
	if p.peekPunct("(") {
		if err := p.skipVariableDefinitions(); err != nil {
			return operationAST{}, err
		}
	}
	if err := p.skipDirectives(); err != nil {
		return operationAST{}, err
	}
	selections, err := p.parseSelectionSet()
	if err != nil {
		return operationAST{}, err
	}
	return operationAST{kind: kind, selections: selections}, nil
}

func (p *parser) parseFragment() (*fragmentAST, error) {
	name, err := p.expectName()
	if err != nil {
		return nil, err
	}
	on, err := p.expectName()
	if err != nil || on != "on" {
		return nil, ErrMalformedDocument
	}
	typeName, err := p.expectName()
	if err != nil {
		return nil, err
	}
	if err := p.skipDirectives(); err != nil {
		return nil, err
	}
	selections, err := p.parseSelectionSet()
	if err != nil {
		return nil, err
	}
	return &fragmentAST{name: name, typeName: typeName, selections: selections}, nil
}

func (p *parser) parseSelectionSet() ([]*astSelection, error) {
	if err := p.expectPunct("{"); err != nil {
		return nil, err
	}
	selections := make([]*astSelection, 0)
	for !p.peekPunct("}") {
		if p.peek().kind == tokenEOF {
			return nil, ErrMalformedDocument
		}
		if p.peekPunct("...") {
			fragmentSelections, err := p.parseFragmentSelection()
			if err != nil {
				return nil, err
			}
			selections = append(selections, fragmentSelections...)
			continue
		}
		field, err := p.parseField()
		if err != nil {
			return nil, err
		}
		selections = append(selections, field)
	}
	p.next()
	if len(selections) == 0 {
		return nil, ErrMalformedDocument
	}
	return selections, nil
}

func (p *parser) parseField() (*astSelection, error) {
	first, err := p.expectName()
	if err != nil {
		return nil, err
	}
	alias := ""
	name := first
	if p.consumePunct(":") {
		alias = first
		name, err = p.expectName()
		if err != nil {
			return nil, err
		}
	}

	var args []Arg
	if p.peekPunct("(") {
		args, err = p.parseArguments()
		if err != nil {
			return nil, err
		}
	}
	if err := p.skipDirectives(); err != nil {
		return nil, err
	}

	var children []*astSelection
	if p.peekPunct("{") {
		children, err = p.parseSelectionSet()
		if err != nil {
			return nil, err
		}
	}
	return &astSelection{kind: astField, alias: alias, name: name, args: args, selections: children}, nil
}

func (p *parser) parseFragmentSelection() ([]*astSelection, error) {
	p.next()
	if p.peekPunct("{") {
		children, err := p.parseSelectionSet()
		if err != nil {
			return nil, err
		}
		return []*astSelection{{kind: astInlineFragment, selections: children}}, nil
	}
	if p.peekPunct("@") {
		if err := p.skipDirectives(); err != nil {
			return nil, err
		}
		children, err := p.parseSelectionSet()
		if err != nil {
			return nil, err
		}
		return []*astSelection{{kind: astInlineFragment, selections: children}}, nil
	}
	name, ok := p.peekName()
	if !ok {
		return nil, ErrMalformedDocument
	}
	p.next()
	if name == "on" {
		if _, err := p.expectName(); err != nil {
			return nil, err
		}
		if err := p.skipDirectives(); err != nil {
			return nil, err
		}
		children, err := p.parseSelectionSet()
		if err != nil {
			return nil, err
		}
		return []*astSelection{{kind: astInlineFragment, selections: children}}, nil
	}
	if err := p.skipDirectives(); err != nil {
		return nil, err
	}
	return []*astSelection{{kind: astFragmentSpread, fragment: name}}, nil
}

func (p *parser) parseArguments() ([]Arg, error) {
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	args := make([]Arg, 0)
	for !p.peekPunct(")") {
		if p.peek().kind == tokenEOF {
			return nil, ErrMalformedDocument
		}
		name, err := p.expectName()
		if err != nil {
			return nil, err
		}
		if err := p.expectPunct(":"); err != nil {
			return nil, err
		}
		value, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		args = append(args, Arg{Name: name, Value: value})
	}
	p.next()
	return args, nil
}

func (p *parser) parseValue() (string, error) {
	tok := p.peek()
	switch tok.kind {
	case tokenNumber, tokenName:
		p.next()
		return tok.text, nil
	case tokenString:
		p.next()
		return canonicalString(tok.text)
	case tokenPunct:
		switch tok.text {
		case "$":
			p.next()
			if _, err := p.expectName(); err != nil {
				return "", err
			}
			return "$", nil
		case "[":
			p.next()
			values := make([]string, 0)
			for !p.peekPunct("]") {
				if p.peek().kind == tokenEOF {
					return "", ErrMalformedDocument
				}
				value, err := p.parseValue()
				if err != nil {
					return "", err
				}
				values = append(values, value)
			}
			p.next()
			return "[" + strings.Join(values, ",") + "]", nil
		case "{":
			p.next()
			type member struct {
				name  string
				value string
			}
			members := make([]member, 0)
			for !p.peekPunct("}") {
				if p.peek().kind == tokenEOF {
					return "", ErrMalformedDocument
				}
				name, err := p.expectName()
				if err != nil {
					return "", err
				}
				if err := p.expectPunct(":"); err != nil {
					return "", err
				}
				value, err := p.parseValue()
				if err != nil {
					return "", err
				}
				members = append(members, member{name: name, value: value})
			}
			p.next()
			sort.SliceStable(members, func(i, j int) bool {
				if members[i].name != members[j].name {
					return members[i].name < members[j].name
				}
				return members[i].value < members[j].value
			})
			rendered := make([]string, 0, len(members))
			for _, member := range members {
				rendered = append(rendered, member.name+"="+member.value)
			}
			return "{" + strings.Join(rendered, ",") + "}", nil
		}
	}
	return "", ErrMalformedDocument
}

func canonicalString(raw string) (string, error) {
	if strings.HasPrefix(raw, `"""`) {
		return raw, nil
	}
	var decoded string
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return "", ErrMalformedDocument
	}
	encoded, err := json.Marshal(decoded)
	if err != nil {
		return "", ErrMalformedDocument
	}
	return string(encoded), nil
}

func (p *parser) skipVariableDefinitions() error {
	if err := p.expectPunct("("); err != nil {
		return err
	}
	for !p.peekPunct(")") {
		if p.peek().kind == tokenEOF {
			return ErrMalformedDocument
		}
		if err := p.expectPunct("$"); err != nil {
			return err
		}
		if _, err := p.expectName(); err != nil {
			return err
		}
		if err := p.expectPunct(":"); err != nil {
			return err
		}
		if err := p.skipTypeReference(); err != nil {
			return err
		}
		if p.consumePunct("=") {
			if _, err := p.parseValue(); err != nil {
				return err
			}
		}
		if err := p.skipDirectives(); err != nil {
			return err
		}
	}
	p.next()
	return nil
}

func (p *parser) skipTypeReference() error {
	if p.consumePunct("[") {
		if err := p.skipTypeReference(); err != nil {
			return err
		}
		if err := p.expectPunct("]"); err != nil {
			return err
		}
	} else if _, err := p.expectName(); err != nil {
		return err
	}
	p.consumePunct("!")
	return nil
}

func (p *parser) skipDirectives() error {
	for p.consumePunct("@") {
		if _, err := p.expectName(); err != nil {
			return err
		}
		if p.peekPunct("(") {
			if _, err := p.parseArguments(); err != nil {
				return err
			}
		}
	}
	return nil
}
