package task

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var (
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

const maxNameBytes = 1024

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

type reference struct {
	scheme  Scheme
	host    string
	port    int
	hasPort bool
	name    string
	rest    string
}

// Screener 在把名字交给目录服务之前做本地裁决。
type Screener struct {
	mu    sync.RWMutex
	hosts []allowEntry
	audit []ScreenRecord
}

// NewScreener 创建一个空白名单、空审计的筛查器。
func NewScreener() *Screener { return &Screener{} }

// Screen 裁决一个用户可控的查找名，并记录审计。
func (s *Screener) Screen(raw string) (ref LookupRef, err error) {
	rec := ScreenRecord{Raw: raw}
	inspected := inspectReference(raw)
	rec.Scheme = inspected.scheme
	rec.Host = inspected.host

	defer func() {
		if err == nil {
			rec.Allowed = true
			rec.Reason = "allowed"
			rec.Scheme = ref.Scheme
			rec.Host = ref.Host
		} else {
			rec.Allowed = false
			rec.Reason = err.Error()
		}

		s.mu.Lock()
		s.audit = append(s.audit, rec)
		s.mu.Unlock()
	}()

	if strings.TrimSpace(raw) == "" {
		return LookupRef{}, ErrEmptyName
	}
	if len(raw) > maxNameBytes {
		return LookupRef{}, ErrNameTooLong
	}

	decoded := decodePercentLayers(raw)
	if strings.TrimSpace(decoded) == "" {
		return LookupRef{}, ErrEmptyName
	}

	if _, nestedErr := s.ExpandNested(decoded); errors.Is(nestedErr, ErrNestedExpression) {
		return LookupRef{}, ErrNestedExpression
	}
	if attrErr := s.RejectAttributes(decoded); attrErr != nil {
		return LookupRef{}, attrErr
	}

	parsed, parseErr := parseReference(decoded)
	rec.Scheme = parsed.scheme
	rec.Host = parsed.host

	if parsed.scheme == "" {
		return LookupRef{}, ErrSchemeNotAllowed
	}
	if parsed.scheme != SchemeLDAP && parsed.scheme != SchemeLDAPS {
		return LookupRef{}, ErrSchemeNotAllowed
	}
	if parseErr != nil {
		return LookupRef{}, parseErr
	}

	port := parsed.port
	if !parsed.hasPort {
		switch parsed.scheme {
		case SchemeLDAP:
			port = 389
		case SchemeLDAPS:
			port = 636
		}
	}

	if !s.hostAllowed(parsed.host, port) {
		return LookupRef{}, ErrHostNotAllowed
	}

	ref = LookupRef{
		Scheme: parsed.scheme,
		Host:   parsed.host,
		Port:   port,
		Name:   parsed.name,
		Raw:    raw,
	}
	return ref, nil
}

// ParseScheme 拆出协议与分隔符之后的剩余串。
func (s *Screener) ParseScheme(raw string) (Scheme, string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", "", ErrEmptyName
	}

	decoded := strings.TrimSpace(decodePercentLayers(raw))
	if decoded == "" {
		return "", "", ErrEmptyName
	}

	separator := strings.Index(decoded, "://")
	if separator <= 0 {
		return "", "", ErrSchemeNotAllowed
	}

	scheme := Scheme(strings.ToLower(decoded[:separator]))
	rest := decoded[separator+3:]
	if scheme != SchemeLDAP && scheme != SchemeLDAPS {
		return scheme, rest, ErrSchemeNotAllowed
	}
	return scheme, rest, nil
}

// AllowHost 把主机与端口登记进白名单。
func (s *Screener) AllowHost(host string, port int) error {
	host = normalizeAllowHost(host)
	if host == "" {
		return ErrInvalidHost
	}
	if port < 1 || port > 65535 {
		return ErrInvalidPort
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, entry := range s.hosts {
		if entry.host == host && entry.port == port {
			return nil
		}
	}
	s.hosts = append(s.hosts, allowEntry{host: host, port: port})
	return nil
}

// RejectAttributes 检查名字里是否带远程类加载属性。
func (s *Screener) RejectAttributes(name string) error {
	decoded := decodePercentLayers(name)
	lower := strings.ToLower(decoded)

	var violations []error
	seen := make(map[string]struct{})
	for i := 0; i < len(lower); i++ {
		for _, attr := range remoteFactoryAttributes {
			if !strings.HasPrefix(lower[i:], attr) {
				continue
			}
			if i > 0 && !isAttributeBoundary(lower[i-1]) {
				continue
			}
			end := i + len(attr)
			if end < len(lower) && !isAttributeEnd(lower[end]) {
				continue
			}

			actual := decoded[i:end]
			key := strings.ToLower(actual)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			violations = append(violations, fmt.Errorf("%w: %s", ErrRemoteFactory, actual))
		}
	}

	if len(violations) == 0 {
		return nil
	}
	return errors.Join(violations...)
}

// ExpandNested 展开名字里的嵌套表达式并给出判定。
func (s *Screener) ExpandNested(raw string) (string, error) {
	decoded := decodePercentLayers(raw)
	expanded, found, malformed := expandNestedText(decoded, 0)
	if found || malformed {
		if expanded == "" {
			expanded = raw
		}
		return expanded, ErrNestedExpression
	}
	return raw, nil
}

// Audit 按发生顺序返回审计记录副本。
func (s *Screener) Audit() []ScreenRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]ScreenRecord, len(s.audit))
	copy(out, s.audit)
	return out
}

// AllowedHosts 返回 host:port 形式的升序白名单副本。
func (s *Screener) AllowedHosts() []string {
	s.mu.RLock()
	entries := make([]allowEntry, len(s.hosts))
	copy(entries, s.hosts)
	s.mu.RUnlock()

	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		out = append(out, net.JoinHostPort(entry.host, strconv.Itoa(entry.port)))
	}
	sort.Strings(out)
	return out
}

// Len 返回审计记录条数。
func (s *Screener) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.audit)
}

// ResetAudit 清空审计记录。
func (s *Screener) ResetAudit() {
	s.mu.Lock()
	s.audit = nil
	s.mu.Unlock()
}

// String 返回可回填到目录查询里的引用文本。
func (l LookupRef) String() string {
	hostPort := net.JoinHostPort(l.Host, strconv.Itoa(l.Port))
	return fmt.Sprintf("%s://%s/%s", l.Scheme.String(), hostPort, l.Name)
}

// String 返回协议的文本形式。
func (sc Scheme) String() string { return string(sc) }

func (s *Screener) hostAllowed(host string, port int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, entry := range s.hosts {
		if entry.host == host && entry.port == port {
			return true
		}
	}
	return false
}

func normalizeAllowHost(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return strings.ToLower(host)
}

func parseReference(input string) (reference, error) {
	var out reference

	trimmed := strings.TrimSpace(input)
	separator := strings.Index(trimmed, "://")
	if separator <= 0 {
		return out, ErrSchemeNotAllowed
	}

	out.scheme = Scheme(strings.ToLower(trimmed[:separator]))
	out.rest = trimmed[separator+3:]

	authority, tail := splitAuthority(out.rest)
	host, port, hasPort, err := parseAuthority(authority)
	out.host = host
	out.port = port
	out.hasPort = hasPort
	if err != nil {
		return out, err
	}

	out.name = pathName(tail)
	return out, nil
}

func splitAuthority(rest string) (string, string) {
	if idx := strings.IndexAny(rest, "/?#"); idx >= 0 {
		return rest[:idx], rest[idx:]
	}
	return rest, ""
}

func parseAuthority(authority string) (string, int, bool, error) {
	authority = strings.TrimSpace(authority)
	if authority == "" {
		return "", 0, false, ErrHostNotAllowed
	}

	var (
		host      string
		portText  string
		hasPort   bool
		remainder string
	)

	if strings.HasPrefix(authority, "[") {
		end := strings.Index(authority, "]")
		if end < 0 {
			return "", 0, false, ErrHostNotAllowed
		}
		host = strings.TrimSpace(authority[1:end])
		remainder = authority[end+1:]
		if remainder != "" {
			if !strings.HasPrefix(remainder, ":") {
				return strings.ToLower(host), 0, false, ErrHostNotAllowed
			}
			hasPort = true
			portText = strings.TrimSpace(remainder[1:])
		}
	} else if colon := strings.LastIndex(authority, ":"); colon >= 0 {
		host = strings.TrimSpace(authority[:colon])
		portText = strings.TrimSpace(authority[colon+1:])
		hasPort = true
	} else {
		host = strings.TrimSpace(authority)
	}

	host = strings.ToLower(host)
	if host == "" {
		return host, 0, hasPort, ErrHostNotAllowed
	}

	if !hasPort {
		return host, 0, false, nil
	}

	port, err := parsePort(portText)
	if err != nil {
		return host, 0, true, err
	}
	return host, port, true, nil
}

func parsePort(text string) (int, error) {
	if text == "" {
		return 0, ErrHostNotAllowed
	}
	for _, ch := range text {
		if ch < '0' || ch > '9' {
			return 0, ErrHostNotAllowed
		}
	}

	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		return 0, ErrHostNotAllowed
	}
	return port, nil
}

func pathName(tail string) string {
	if !strings.HasPrefix(tail, "/") {
		return ""
	}
	path := tail[1:]
	if idx := strings.IndexAny(path, "?#"); idx >= 0 {
		path = path[:idx]
	}
	return path
}

func inspectReference(raw string) reference {
	decoded := decodePercentLayers(raw)
	if strings.Contains(decoded, "${") {
		if expanded, _, _ := expandNestedText(decoded, 0); expanded != "" {
			decoded = expanded
		}
	}
	parsed, _ := parseReference(decoded)
	return parsed
}

func decodePercentLayers(input string) string {
	decoded := input
	for i := 0; i <= len(input); i++ {
		next := decodePercentOnce(decoded)
		if next == decoded {
			break
		}
		decoded = next
	}
	return decoded
}

func decodePercentOnce(input string) string {
	var out strings.Builder
	out.Grow(len(input))

	for i := 0; i < len(input); i++ {
		if input[i] == '%' && i+2 < len(input) {
			hi, okHi := hexValue(input[i+1])
			lo, okLo := hexValue(input[i+2])
			if okHi && okLo {
				out.WriteByte(hi<<4 | lo)
				i += 2
				continue
			}
		}
		out.WriteByte(input[i])
	}
	return out.String()
}

func hexValue(ch byte) (byte, bool) {
	switch {
	case ch >= '0' && ch <= '9':
		return ch - '0', true
	case ch >= 'a' && ch <= 'f':
		return ch - 'a' + 10, true
	case ch >= 'A' && ch <= 'F':
		return ch - 'A' + 10, true
	default:
		return 0, false
	}
}

func isAttributeBoundary(ch byte) bool {
	switch ch {
	case '?', '&', ';', ',', '(', ')', '[', ']', '/', '#', ' ', '\t', '\r', '\n':
		return true
	default:
		return false
	}
}

func isAttributeEnd(ch byte) bool {
	switch ch {
	case '=', ':', '?', '&', ';', ',', ')', ']', '#', ' ', '\t', '\r', '\n':
		return true
	default:
		return false
	}
}

func expandNestedText(input string, depth int) (string, bool, bool) {
	var out strings.Builder
	found := false
	malformed := false

	for i := 0; i < len(input); {
		if !strings.HasPrefix(input[i:], "${") {
			out.WriteByte(input[i])
			i++
			continue
		}

		found = true
		close := matchingBrace(input, i)
		if close < 0 {
			malformed = true
			out.WriteString(input[i:])
			break
		}

		content := input[i+2 : close]
		expandedContent := content
		if depth < 2 {
			var nestedFound, nestedMalformed bool
			expandedContent, nestedFound, nestedMalformed = expandNestedText(content, depth+1)
			found = found || nestedFound
			malformed = malformed || nestedMalformed
		}

		out.WriteString(evaluateExpression(expandedContent))
		i = close + 1
	}

	return out.String(), found, malformed
}

func matchingBrace(input string, start int) int {
	depth := 0
	for i := start; i < len(input); {
		switch {
		case strings.HasPrefix(input[i:], "${"):
			depth++
			i += 2
		case input[i] == '}':
			depth--
			if depth == 0 {
				return i
			}
			i++
		default:
			i++
		}
	}
	return -1
}

func evaluateExpression(content string) string {
	colon := strings.IndexByte(content, ':')
	if colon < 0 {
		return content
	}

	switch strings.ToLower(content[:colon]) {
	case "lower":
		return strings.ToLower(content[colon+1:])
	case "upper":
		return strings.ToUpper(content[colon+1:])
	case "jndi":
		return content[colon+1:]
	default:
		return content
	}
}

var remoteFactoryAttributes = []string{
	"factory",
	"classfactory",
	"classfactorylocation",
	"codebase",
	"javacodebase",
	"javaclassname",
	"javafactory",
	"javaobjects",
	"javaremotelocation",
	"javaserializeddata",
}
