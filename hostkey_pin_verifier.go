package task

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

var (
	// ErrInvalidLine 表示 known_hosts 行无法解析。
	ErrInvalidLine = errors.New("invalid known_hosts line")
	// ErrUnknownMarker 表示无法识别的行标记。
	ErrUnknownMarker = errors.New("unknown marker")
	// ErrUnknownHost 表示主机既无条目也无钉扎记录。
	ErrUnknownHost = errors.New("unknown host")
	// ErrNoPin 表示主机没有可用的钉扎指纹。
	ErrNoPin = errors.New("no pinned key for host")
	// ErrRevokedHostKey 表示命中被撤销的主机密钥。
	ErrRevokedHostKey = errors.New("revoked host key")
	// ErrAlgorithmNotPinned 表示算法不在允许白名单内。
	ErrAlgorithmNotPinned = errors.New("algorithm not pinned")
	// ErrInvalidFingerprint 表示指纹格式不合法。
	ErrInvalidFingerprint = errors.New("invalid fingerprint")
	// ErrInvalidAlgorithm 表示算法白名单取值不合法。
	ErrInvalidAlgorithm = errors.New("invalid algorithm")
	// ErrInvalidBlob 表示主机密钥 blob 为空。
	ErrInvalidBlob = errors.New("invalid key blob")
)

// 校验结论取值。
const (
	VerdictOK   = "ok"
	VerdictDeny = "deny"
)

// Fingerprint 是主机密钥指纹。
type Fingerprint string

// KnownEntry 是 known_hosts 中的一条条目。
type KnownEntry struct {
	Hosts       []string
	Marker      string
	Algorithm   string
	Blob        []byte
	Hashed      bool
	Fingerprint Fingerprint
}

// KnownHosts 是一次解析得到的条目集合。
type KnownHosts struct {
	Entries []KnownEntry
}

// PinVerdict 是一次主机密钥校验的结论。
type PinVerdict struct {
	Status      string
	Host        string
	Fingerprint Fingerprint
}

// OK 判断校验是否放行。
func (v PinVerdict) OK() bool {
	return v.Status == VerdictOK
}

// HostKeyPin 解析 known_hosts 并裁决主机密钥校验。
type HostKeyPin struct {
	mu         sync.RWMutex
	entries    []KnownEntry
	pins       map[string]map[Fingerprint]bool
	revoked    map[Fingerprint]bool
	algorithms map[string]bool
	algSet     bool
}

// NewHostKeyPin 创建主机密钥校验器。
func NewHostKeyPin() *HostKeyPin {
	return &HostKeyPin{
		pins:    make(map[string]map[Fingerprint]bool),
		revoked: make(map[Fingerprint]bool),
	}
}

const (
	markerRevoked       = "@revoked"
	markerCertAuthority = "@cert-authority"

	defaultPort = 22

	fingerprintPrefix = "SHA256:"
)

// fingerprintOf 计算主机密钥 blob 的 SHA256 指纹。
func fingerprintOf(blob []byte) Fingerprint {
	sum := sha256.Sum256(blob)
	return Fingerprint(fingerprintPrefix + base64.StdEncoding.EncodeToString(sum[:]))
}

// matchHost 判断 known_hosts 主机模式是否匹配归一后的主机名。
func matchHost(pattern, normalized string) bool {
	if strings.HasPrefix(pattern, "|1|") {
		return matchHashedHost(pattern, normalized)
	}
	pn, err := normalizeHostPort(pattern, defaultPort)
	if err != nil {
		return false
	}
	return pn == normalized
}

// matchHashedHost 用 HMAC-SHA1(salt, 归一后的主机) 比较哈希主机名。
func matchHashedHost(pattern, normalized string) bool {
	parts := strings.Split(pattern, "|")
	if len(parts) != 4 || parts[0] != "" || parts[1] != "1" {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte(normalized))
	return hmac.Equal(mac.Sum(nil), want)
}

// entryMatchesHost 判断条目是否属于归一后的主机。
func entryMatchesHost(e KnownEntry, normalized string) bool {
	for _, h := range e.Hosts {
		if matchHost(h, normalized) {
			return true
		}
	}
	return false
}

// ParseKnownHosts 解析 known_hosts 文本并替换当前条目集合。
func (p *HostKeyPin) ParseKnownHosts(raw []byte) (*KnownHosts, error) {
	var entries []KnownEntry
	var revoked []Fingerprint
	lines := strings.Split(string(raw), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		marker := ""
		if len(fields) > 0 && strings.HasPrefix(fields[0], "@") {
			marker = fields[0]
			fields = fields[1:]
			if marker != markerRevoked && marker != markerCertAuthority {
				return nil, fmt.Errorf("%w: %s", ErrUnknownMarker, marker)
			}
		}
		if len(fields) < 3 {
			return nil, fmt.Errorf("%w: %q", ErrInvalidLine, line)
		}
		hosts := strings.Split(fields[0], ",")
		for _, h := range hosts {
			if h == "" {
				return nil, fmt.Errorf("%w: %q", ErrInvalidLine, line)
			}
		}
		blob, err := base64.StdEncoding.DecodeString(fields[2])
		if err != nil || len(blob) == 0 {
			return nil, fmt.Errorf("%w: %q", ErrInvalidLine, line)
		}
		entry := KnownEntry{
			Hosts:       hosts,
			Marker:      marker,
			Algorithm:   fields[1],
			Blob:        blob,
			Hashed:      strings.HasPrefix(hosts[0], "|1|"),
			Fingerprint: fingerprintOf(blob),
		}
		entries = append(entries, entry)
		if marker == markerRevoked {
			revoked = append(revoked, entry.Fingerprint)
		}
	}

	p.mu.Lock()
	p.entries = entries
	for _, fp := range revoked {
		p.revoked[fp] = true
	}
	p.mu.Unlock()

	return &KnownHosts{Entries: entries}, nil
}

// Verify 校验一次主机密钥。
func (p *HostKeyPin) Verify(host string, port uint16, alg string, blob []byte) (PinVerdict, error) {
	if len(blob) == 0 {
		return PinVerdict{}, ErrInvalidBlob
	}
	norm, err := p.NormalizeHost(host, port)
	if err != nil {
		return PinVerdict{}, err
	}
	fp := fingerprintOf(blob)

	p.mu.RLock()
	defer p.mu.RUnlock()

	// 撤销命中优先于一切放行。
	if p.revoked[fp] {
		return PinVerdict{Status: VerdictDeny, Host: norm, Fingerprint: fp}, ErrRevokedHostKey
	}

	// 算法白名单检查先于指纹比对。
	if p.algSet && !p.algorithms[alg] {
		return PinVerdict{Status: VerdictDeny, Host: norm, Fingerprint: fp}, ErrAlgorithmNotPinned
	}

	// 已登记钉扎的主机以钉扎集合为准。
	if pins, ok := p.pins[norm]; ok {
		if pins[fp] {
			return PinVerdict{Status: VerdictOK, Host: norm, Fingerprint: fp}, nil
		}
		return PinVerdict{Status: VerdictDeny, Host: norm, Fingerprint: fp}, nil
	}

	known := false
	for _, e := range p.entries {
		if !entryMatchesHost(e, norm) {
			continue
		}
		known = true
		// @revoked 与 @cert-authority 条目不参与普通主机密钥比对。
		if e.Marker != "" {
			continue
		}
		if e.Algorithm == alg && bytes.Equal(e.Blob, blob) {
			return PinVerdict{Status: VerdictOK, Host: norm, Fingerprint: fp}, nil
		}
	}
	if !known {
		return PinVerdict{}, ErrUnknownHost
	}
	return PinVerdict{Status: VerdictDeny, Host: norm, Fingerprint: fp}, nil
}

// HashHost 生成主机名的哈希形式。
func (p *HostKeyPin) HashHost(host string) (string, error) {
	norm, err := p.NormalizeHost(host, defaultPort)
	if err != nil {
		return "", err
	}
	salt := make([]byte, sha1.Size)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte(norm))
	return "|1|" + base64.StdEncoding.EncodeToString(salt) + "|" +
		base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// Pin 为指定主机登记钉扎指纹。
func (p *HostKeyPin) Pin(host string, fp Fingerprint) error {
	s := string(fp)
	if !strings.HasPrefix(s, fingerprintPrefix) || strings.TrimSpace(strings.TrimPrefix(s, fingerprintPrefix)) == "" {
		return ErrInvalidFingerprint
	}
	norm, err := p.NormalizeHost(host, defaultPort)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pins[norm] == nil {
		p.pins[norm] = make(map[Fingerprint]bool)
	}
	p.pins[norm][fp] = true
	return nil
}

// Revoked 判断指纹是否被撤销。
func (p *HostKeyPin) Revoked(fp Fingerprint) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.revoked[fp]
}

// AllowAlgorithms 设定算法白名单。
func (p *HostKeyPin) AllowAlgorithms(algs []string) error {
	if len(algs) == 0 {
		return ErrInvalidAlgorithm
	}
	set := make(map[string]bool, len(algs))
	for _, a := range algs {
		if strings.TrimSpace(a) == "" {
			return ErrInvalidAlgorithm
		}
		set[a] = true
	}
	p.mu.Lock()
	p.algorithms = set
	p.algSet = true
	p.mu.Unlock()
	return nil
}

// Entries 返回指定主机的全部条目。
func (p *HostKeyPin) Entries(host string) []KnownEntry {
	norm, err := p.NormalizeHost(host, defaultPort)
	if err != nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	var out []KnownEntry
	for _, e := range p.entries {
		if entryMatchesHost(e, norm) {
			out = append(out, e)
		}
	}
	return out
}

// NormalizeHost 把主机与端口归一为 host 或 [host]:port 形式。
func (p *HostKeyPin) NormalizeHost(host string, port uint16) (string, error) {
	return normalizeHostPort(host, int(port))
}

// normalizeHostPort 归一主机与端口：默认端口省略，非默认端口用 [host]:port
// 形式，IPv6 字面量始终保留方括号。
func normalizeHostPort(host string, port int) (string, error) {
	h := strings.TrimSpace(host)
	if h == "" {
		return "", errors.New("empty host")
	}

	if strings.HasPrefix(h, "[") {
		end := strings.Index(h, "]")
		if end < 0 {
			return "", fmt.Errorf("malformed bracketed host %q", host)
		}
		inner := h[1:end]
		rest := h[end+1:]
		if rest != "" {
			if !strings.HasPrefix(rest, ":") {
				return "", fmt.Errorf("malformed bracketed host %q", host)
			}
			p, err := parsePort(rest[1:])
			if err != nil {
				return "", err
			}
			port = p
		}
		h = inner
	} else if strings.Count(h, ":") == 1 {
		// host:port 形式；IPv6 字面量含多个冒号，不在此分支。
		idx := strings.LastIndex(h, ":")
		if p, err := parsePort(h[idx+1:]); err == nil {
			h = h[:idx]
			port = p
		}
	}

	if h == "" {
		return "", errors.New("empty host")
	}
	if port <= 0 {
		port = defaultPort
	}
	if port > 65535 {
		return "", fmt.Errorf("invalid port %d", port)
	}

	isIPv6 := strings.Contains(h, ":")
	if port == defaultPort {
		if isIPv6 {
			return "[" + h + "]", nil
		}
		return h, nil
	}
	return "[" + h + "]:" + strconv.Itoa(port), nil
}

func parsePort(s string) (int, error) {
	p, err := strconv.Atoi(s)
	if err != nil || p <= 0 || p > 65535 {
		return 0, fmt.Errorf("invalid port %q", s)
	}
	return p, nil
}
