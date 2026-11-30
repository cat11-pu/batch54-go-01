package task

import (
	"errors"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrEmptyClientID          = errors.New("empty client id")
	ErrEmptyRedirectList      = errors.New("empty redirect list")
	ErrTooManyRedirects       = errors.New("too many redirect uris")
	ErrInvalidURI             = errors.New("invalid uri")
	ErrURIHasQueryAndFragment = errors.New("uri has query or fragment")
	ErrDuplicateRedirect      = errors.New("duplicate redirect uri")
	ErrUnknownClient          = errors.New("unknown client")
)

const (
	maxRedirects = 32
	maxAuditSize = 256
)

// Verdict 是一次回调地址裁决的结果。
type Verdict struct {
	Allowed bool
	Reason  string
}

func (v Verdict) String() string {
	if v.Allowed {
		return "allow"
	}
	return "deny"
}

// Normalized 是回调地址的规范化分量。
type Normalized struct {
	Scheme string
	Host   string
	Port   string
	Path   string
	User   string
}

// ClientRedirect 是注册表里的一条回调地址。
type ClientRedirect struct {
	ClientID string
	URI      string
	Scheme   string
	Host     string
	Port     string
	Path     string
	Loopback bool
}

// MatchRecord 是一次裁决的审计记录。
type MatchRecord struct {
	ClientID string
	Raw      string
	Allowed  bool
	Reason   string
	At       time.Time
}

// Registry 持有各客户端的回调地址快照。
type Registry struct {
	mu      sync.RWMutex
	clients map[string]*clientState
	auditMu sync.Mutex
	audit   []MatchRecord
}

type clientState struct {
	redirects    []ClientRedirect
	allowLoop    bool
	allowSubpath bool
}

func NewRegistry() *Registry {
	return &Registry{clients: make(map[string]*clientState)}
}

// isLoopbackIPLiteral 仅承认 127.0.0.1 与 ::1 两个回环 IP 字面量，
// localhost 等名称不享受回环豁免。
func isLoopbackIPLiteral(host string) bool {
	return host == "127.0.0.1" || host == "::1"
}

// buildURI 用规范化分量重建完整地址；IPv6 主机重新加回方括号。
func buildURI(n Normalized) string {
	host := n.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if n.Port != "" {
		host = host + ":" + n.Port
	}
	if n.User != "" {
		host = n.User + "@" + host
	}
	return n.Scheme + "://" + host + n.Path
}

// Normalize 解析绝对地址：scheme 与主机小写化，路径、末尾斜杠与端口原样保留，
// 用户信息单独放入 User 字段。解析失败或缺少 scheme、主机时返回 ErrInvalidURI。
func Normalize(raw string) (Normalized, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" || u.Hostname() == "" {
		return Normalized{}, ErrInvalidURI
	}
	user := ""
	if u.User != nil {
		user = u.User.String()
	}
	return Normalized{
		Scheme: strings.ToLower(u.Scheme),
		Host:   strings.ToLower(u.Hostname()),
		Port:   u.Port(),
		Path:   u.Path,
		User:   user,
	}, nil
}

// Register 整份替换客户端的回调地址快照；任一条目不合法则整体失败，旧快照保持原样。
func (r *Registry) Register(clientID string, uris []string) error {
	if clientID == "" {
		return ErrEmptyClientID
	}
	if len(uris) == 0 {
		return ErrEmptyRedirectList
	}

	redirects := make([]ClientRedirect, 0, len(uris))
	seen := make(map[string]struct{}, len(uris))
	for _, raw := range uris {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" || u.Hostname() == "" {
			return ErrInvalidURI
		}
		if u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
			return ErrURIHasQueryAndFragment
		}

		normalized, err := Normalize(raw)
		if err != nil {
			return err
		}
		switch normalized.Scheme {
		case "https":
		case "http":
			if !isLoopbackIPLiteral(normalized.Host) {
				return ErrInvalidURI
			}
		default:
			return ErrInvalidURI
		}

		canonical := buildURI(normalized)
		if _, dup := seen[canonical]; dup {
			return ErrDuplicateRedirect
		}
		seen[canonical] = struct{}{}

		redirects = append(redirects, ClientRedirect{
			ClientID: clientID,
			URI:      canonical,
			Scheme:   normalized.Scheme,
			Host:     normalized.Host,
			Port:     normalized.Port,
			Path:     normalized.Path,
			Loopback: isLoopbackIPLiteral(normalized.Host),
		})
	}
	if len(redirects) > maxRedirects {
		return ErrTooManyRedirects
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.clients[clientID]
	if state == nil {
		state = &clientState{}
		r.clients[clientID] = state
	}
	// 整体替换，旧地址立即失效；客户端级开关保留。
	state.redirects = redirects
	return nil
}

// Match 对回调地址做精确分量裁决，并为每次有效裁决追加审计记录。
func (r *Registry) Match(clientID, raw string) (ClientRedirect, Verdict, error) {
	normalized, err := Normalize(raw)
	if err != nil {
		return ClientRedirect{}, Verdict{}, ErrInvalidURI
	}

	r.mu.RLock()
	state, known := r.clients[clientID]
	if !known {
		r.mu.RUnlock()
		return ClientRedirect{}, Verdict{}, ErrUnknownClient
	}

	var deny Verdict
	haveDeny := false
	for _, registered := range state.redirects {
		if normalized.Scheme != registered.Scheme {
			if !haveDeny {
				deny = Verdict{Allowed: false, Reason: "scheme_mismatch"}
				haveDeny = true
			}
			continue
		}
		if normalized.Host != registered.Host {
			if !haveDeny {
				deny = Verdict{Allowed: false, Reason: "host_mismatch"}
				haveDeny = true
			}
			continue
		}

		portOK := normalized.Port == registered.Port
		if !portOK {
			loopbackExempt := state.allowLoop &&
				normalized.Scheme == "http" &&
				isLoopbackIPLiteral(normalized.Host)
			if loopbackExempt {
				r.recordAudit(clientID, raw, true, "allow_loopback_port")
				redirect := registered
				redirect.ClientID = clientID
				r.mu.RUnlock()
				return redirect, Verdict{Allowed: true, Reason: "allow_loopback_port"}, nil
			}
			if !haveDeny {
				deny = Verdict{Allowed: false, Reason: "port_mismatch"}
				haveDeny = true
			}
			continue
		}

		switch {
		case normalized.Path == registered.Path:
			redirect := registered
			redirect.ClientID = clientID
			r.recordAudit(clientID, raw, true, "allow")
			r.mu.RUnlock()
			return redirect, Verdict{Allowed: true, Reason: "allow"}, nil
		case state.allowSubpath && isSubPath(registered.Path, normalized.Path):
			redirect := registered
			redirect.ClientID = clientID
			r.recordAudit(clientID, raw, true, "allow_subpath")
			r.mu.RUnlock()
			return redirect, Verdict{Allowed: true, Reason: "allow_subpath"}, nil
		default:
			if !haveDeny {
				deny = Verdict{Allowed: false, Reason: "path_prefix"}
				haveDeny = true
			}
		}
	}

	if !haveDeny {
		deny = Verdict{Allowed: false, Reason: "path_prefix"}
	}
	r.recordAudit(clientID, raw, false, deny.Reason)
	r.mu.RUnlock()
	return ClientRedirect{}, deny, nil
}

// recordAudit 追加审计记录，超过 256 条时丢弃最旧记录。
func (r *Registry) recordAudit(clientID, raw string, allowed bool, reason string) {
	r.auditMu.Lock()
	defer r.auditMu.Unlock()
	r.audit = append(r.audit, MatchRecord{
		ClientID: clientID,
		Raw:      raw,
		Allowed:  allowed,
		Reason:   reason,
		At:       time.Now(),
	})
	if len(r.audit) > maxAuditSize {
		r.audit = r.audit[len(r.audit)-maxAuditSize:]
	}
}

// isSubPath 判断 path 是否为 base 的合法子路径：
// 必须以 base+"/" 开头，且每一段都不是 "." 或 ".."。
func isSubPath(base, path string) bool {
	prefix := base
	if prefix != "/" {
		prefix += "/"
	}
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	rest := strings.TrimPrefix(path, prefix)
	for _, segment := range strings.Split(rest, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// AllowLoopback 开关客户端的回环任意端口豁免；未知客户端返回 ErrUnknownClient。
func (r *Registry) AllowLoopback(clientID string, on bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.clients[clientID]
	if !ok {
		return ErrUnknownClient
	}
	state.allowLoop = on
	return nil
}

// AllowSubpaths 开关客户端的注册路径子目录放行；未知客户端返回 ErrUnknownClient。
func (r *Registry) AllowSubpaths(clientID string, on bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.clients[clientID]
	if !ok {
		return ErrUnknownClient
	}
	state.allowSubpath = on
	return nil
}

func (r *Registry) Diff(clientID string, next []string) (added, removed []string) {
	nextSet := make(map[string]struct{}, len(next))
	for _, raw := range next {
		normalized, err := Normalize(raw)
		if err != nil {
			continue
		}
		if normalized.Scheme != "https" &&
			!(normalized.Scheme == "http" && isLoopbackIPLiteral(normalized.Host)) {
			continue
		}
		nextSet[buildURI(normalized)] = struct{}{}
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	currentSet := make(map[string]struct{})
	state := r.clients[clientID]
	if state != nil {
		for _, redirect := range state.redirects {
			currentSet[redirect.URI] = struct{}{}
		}
	}

	for uri := range nextSet {
		if _, exists := currentSet[uri]; !exists {
			added = append(added, uri)
		}
	}
	for uri := range currentSet {
		if _, exists := nextSet[uri]; !exists {
			removed = append(removed, uri)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

// Audit 按调用顺序返回最近的裁决记录快照，最多 256 条。
func (r *Registry) Audit() []MatchRecord {
	r.auditMu.Lock()
	defer r.auditMu.Unlock()
	records := make([]MatchRecord, len(r.audit))
	copy(records, r.audit)
	return records
}

// Registered 返回客户端当前注册地址的副本；未知客户端返回 nil。
func (r *Registry) Registered(clientID string) []ClientRedirect {
	r.mu.RLock()
	defer r.mu.RUnlock()
	state := r.clients[clientID]
	if state == nil {
		return nil
	}
	redirects := make([]ClientRedirect, len(state.redirects))
	copy(redirects, state.redirects)
	return redirects
}

// Remove 删除整个客户端及其快照；未知客户端不报错。
func (r *Registry) Remove(clientID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.clients, clientID)
	return nil
}
