package task

import (
	"errors"
	"io"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrInvalidKey 表示公钥条目无法解析或字段缺失。
	ErrInvalidKey = errors.New("invalid authorized key")
	// ErrTooManyKeys 表示条目数超过上限。
	ErrTooManyKeys = errors.New("too many authorized keys")
	// ErrInvalidOverlap 表示重叠期取值不合法。
	ErrInvalidOverlap = errors.New("invalid overlap window")
	// ErrNoSuchFingerprint 表示未找到指定指纹。
	ErrNoSuchFingerprint = errors.New("fingerprint not found")
)

// Fingerprint 是公钥指纹，形如 SHA256:xxxx。
type Fingerprint string

// AuthorizedKey 是 authorized_keys 中的一条条目。
type AuthorizedKey struct {
	Options     []string
	Algorithm   string
	Blob        []byte
	Comment     string
	Fingerprint Fingerprint
}

// Plan 是一次轮换的执行计划。
type Plan struct {
	Keys    []AuthorizedKey
	Added   Fingerprint
	ApplyAt time.Time
	Overlap time.Duration
}

// KeyRotation 负责解析、轮换与发布 authorized_keys。
type KeyRotation struct {
	maxEntries int
}

// NewKeyRotation 创建轮换器，maxEntries 小于等于 0 时取默认上限 2048。
func NewKeyRotation(maxEntries int) *KeyRotation {
	return &KeyRotation{}
}

// ParseKeys 解析 authorized_keys 文本。
func (r *KeyRotation) ParseKeys(raw []byte) ([]AuthorizedKey, error) {
	return nil, errNotImplemented
}

// Rotate 生成新旧公钥并存的轮换计划。
func (r *KeyRotation) Rotate(cur []AuthorizedKey, next AuthorizedKey, overlap time.Duration) (Plan, error) {
	return Plan{}, errNotImplemented
}

// Commit 返回计划中待落盘的条目。
func (r *KeyRotation) Commit(p Plan) ([]AuthorizedKey, error) {
	return nil, errNotImplemented
}

// Retire 删除指定指纹的条目。
func (r *KeyRotation) Retire(keys []AuthorizedKey, fp Fingerprint) ([]AuthorizedKey, error) {
	return nil, errNotImplemented
}

// Verify 在原始文本中查找指定指纹。
func (r *KeyRotation) Verify(raw []byte, fp Fingerprint) (bool, Fingerprint, error) {
	return false, "", errNotImplemented
}

// Publish 按指纹字典序把条目写回文本形式。
func (r *KeyRotation) Publish(w io.Writer, keys []AuthorizedKey) error {
	return errNotImplemented
}

// Expire 按重叠期裁剪计划中的旧条目。
func (r *KeyRotation) Expire(p Plan, now time.Time) ([]AuthorizedKey, error) {
	return nil, errNotImplemented
}

// Fingerprint 计算公钥 blob 的指纹。
func (r *KeyRotation) Fingerprint(blob []byte) Fingerprint {
	return ""
}

// Limit 返回当前条目上限。
func (r *KeyRotation) Limit() int {
	return 0
}
