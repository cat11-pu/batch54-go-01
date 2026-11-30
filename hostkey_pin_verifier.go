package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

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
	return false
}

// HostKeyPin 解析 known_hosts 并裁决主机密钥校验。
type HostKeyPin struct {
	entries    []KnownEntry
	pins       map[string][]Fingerprint
	revoked    map[Fingerprint]bool
	algorithms []string
	algSet     bool
}

// NewHostKeyPin 创建主机密钥校验器。
func NewHostKeyPin() *HostKeyPin {
	return &HostKeyPin{}
}

// ParseKnownHosts 解析 known_hosts 文本并替换当前条目集合。
func (p *HostKeyPin) ParseKnownHosts(raw []byte) (*KnownHosts, error) {
	return nil, errNotImplemented
}

// Verify 校验一次主机密钥。
func (p *HostKeyPin) Verify(host string, port uint16, alg string, blob []byte) (PinVerdict, error) {
	return PinVerdict{}, errNotImplemented
}

// HashHost 生成主机名的哈希形式。
func (p *HostKeyPin) HashHost(host string) (string, error) {
	return "", errNotImplemented
}

// Pin 为指定主机登记钉扎指纹。
func (p *HostKeyPin) Pin(host string, fp Fingerprint) error {
	return errNotImplemented
}

// Revoked 判断指纹是否被撤销。
func (p *HostKeyPin) Revoked(fp Fingerprint) bool {
	return false
}

// AllowAlgorithms 设定算法白名单。
func (p *HostKeyPin) AllowAlgorithms(algs []string) error {
	return errNotImplemented
}

// Entries 返回指定主机的全部条目。
func (p *HostKeyPin) Entries(host string) []KnownEntry {
	return nil
}

// NormalizeHost 把主机与端口归一为 host 或 [host]:port 形式。
func (p *HostKeyPin) NormalizeHost(host string, port uint16) (string, error) {
	return "", errNotImplemented
}
