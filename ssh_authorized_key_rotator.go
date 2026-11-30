package task

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"sort"
	"strings"
	"time"
)

var (
	// ErrInvalidKey 表示公钥条目无法解析或字段缺失。
	ErrInvalidKey = errors.New("invalid authorized key")
	// ErrTooManyKeys 表示条目数超过上限。
	ErrTooManyKeys = errors.New("too many authorized keys")
	// ErrInvalidOverlap 表示重叠期取值不合法。
	ErrInvalidOverlap = errors.New("invalid overlap window")
	// ErrNoSuchFingerprint 表示未找到指定指纹。
	ErrNoSuchFingerprint = errors.New("fingerprint not found")
)

const defaultMaxEntries = 2048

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
	if maxEntries <= 0 {
		maxEntries = defaultMaxEntries
	}
	return &KeyRotation{maxEntries: maxEntries}
}

// ParseKeys 解析 authorized_keys 文本。
func (r *KeyRotation) ParseKeys(raw []byte) ([]AuthorizedKey, error) {
	limit := r.limit()
	lines := strings.Split(string(raw), "\n")
	keys := make([]AuthorizedKey, 0)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		key, err := parseKeyLine(line)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
		if len(keys) > limit {
			return nil, ErrTooManyKeys
		}
	}

	return keys, nil
}

// Rotate 生成新旧公钥并存的轮换计划。
func (r *KeyRotation) Rotate(cur []AuthorizedKey, next AuthorizedKey, overlap time.Duration) (Plan, error) {
	if overlap <= 0 {
		return Plan{}, ErrInvalidOverlap
	}
	if next.Algorithm == "" || len(next.Blob) == 0 {
		return Plan{}, ErrInvalidKey
	}

	limit := r.limit()
	if len(cur)+1 > limit {
		return Plan{}, ErrTooManyKeys
	}

	keys := make([]AuthorizedKey, 0, len(cur)+1)
	for _, key := range cur {
		copied := cloneKey(key)
		if copied.Fingerprint == "" && len(copied.Blob) > 0 {
			copied.Fingerprint = fingerprintBlob(copied.Blob)
		}
		keys = append(keys, copied)
	}

	added := cloneKey(next)
	added.Fingerprint = fingerprintBlob(added.Blob)
	keys = append(keys, added)

	return Plan{
		Keys:    keys,
		Added:   added.Fingerprint,
		ApplyAt: time.Now(),
		Overlap: overlap,
	}, nil
}

// Commit 返回计划中待落盘的条目。
func (r *KeyRotation) Commit(p Plan) ([]AuthorizedKey, error) {
	return cloneKeys(p.Keys), nil
}

// Retire 删除指定指纹的条目。
func (r *KeyRotation) Retire(keys []AuthorizedKey, fp Fingerprint) ([]AuthorizedKey, error) {
	out := make([]AuthorizedKey, 0, len(keys))
	for _, key := range keys {
		if fingerprintsEqual(keyFingerprint(key), fp) {
			continue
		}
		out = append(out, cloneKey(key))
	}
	return out, nil
}

// Verify 在原始文本中查找指定指纹。
func (r *KeyRotation) Verify(raw []byte, fp Fingerprint) (bool, Fingerprint, error) {
	keys, err := r.ParseKeys(raw)
	if err != nil {
		return false, "", err
	}

	for _, key := range keys {
		if fingerprintsEqual(key.Fingerprint, fp) {
			return true, key.Fingerprint, nil
		}
	}
	return false, "", nil
}

// Publish 按指纹字典序把条目写回文本形式。
func (r *KeyRotation) Publish(w io.Writer, keys []AuthorizedKey) error {
	ordered := cloneKeys(keys)
	sort.SliceStable(ordered, func(i, j int) bool {
		return keyFingerprint(ordered[i]) < keyFingerprint(ordered[j])
	})

	var out strings.Builder
	for _, key := range ordered {
		if len(key.Options) > 0 {
			out.WriteString(strings.Join(key.Options, ","))
			out.WriteByte(' ')
		}
		out.WriteString(key.Algorithm)
		out.WriteByte(' ')
		out.WriteString(base64.StdEncoding.EncodeToString(key.Blob))
		if key.Comment != "" {
			out.WriteByte(' ')
			out.WriteString(key.Comment)
		}
		out.WriteByte('\n')
	}

	return writeAll(w, []byte(out.String()))
}

// Expire 按重叠期裁剪计划中的旧条目。
func (r *KeyRotation) Expire(p Plan, now time.Time) ([]AuthorizedKey, error) {
	if p.Overlap > 0 && now.Before(p.ApplyAt.Add(p.Overlap)) {
		return cloneKeys(p.Keys), nil
	}

	out := make([]AuthorizedKey, 0, len(p.Keys))
	for _, key := range p.Keys {
		if fingerprintsEqual(keyFingerprint(key), p.Added) {
			out = append(out, cloneKey(key))
		}
	}
	return out, nil
}

// Fingerprint 计算公钥 blob 的指纹。
func (r *KeyRotation) Fingerprint(blob []byte) Fingerprint {
	return fingerprintBlob(blob)
}

// Limit 返回当前条目上限。
func (r *KeyRotation) Limit() int {
	return r.limit()
}

func (r *KeyRotation) limit() int {
	if r == nil || r.maxEntries <= 0 {
		return defaultMaxEntries
	}
	return r.maxEntries
}

type fieldSpan struct {
	text       string
	start, end int
}

func parseKeyLine(line string) (AuthorizedKey, error) {
	fields, err := splitFields(line)
	if err != nil {
		return AuthorizedKey{}, err
	}
	if len(fields) < 2 {
		return AuthorizedKey{}, ErrInvalidKey
	}

	algorithmIndex := 0
	if isOptionField(fields[0].text) {
		algorithmIndex = 1
	}
	blobIndex := algorithmIndex + 1
	if blobIndex >= len(fields) {
		return AuthorizedKey{}, ErrInvalidKey
	}

	blob, err := decodeBlob(fields[blobIndex].text)
	if err != nil {
		return AuthorizedKey{}, ErrInvalidKey
	}

	key := AuthorizedKey{
		Algorithm: fields[algorithmIndex].text,
		Blob:      blob,
	}
	if key.Algorithm == "" {
		return AuthorizedKey{}, ErrInvalidKey
	}

	if algorithmIndex == 1 {
		options, err := splitOptions(fields[0].text)
		if err != nil {
			return AuthorizedKey{}, err
		}
		key.Options = options
	}

	if blobIndex+1 < len(fields) {
		key.Comment = strings.TrimSpace(line[fields[blobIndex].end:])
	}
	key.Fingerprint = fingerprintBlob(blob)

	return key, nil
}

func splitFields(line string) ([]fieldSpan, error) {
	fields := make([]fieldSpan, 0, 4)
	i := 0
	for i < len(line) {
		for i < len(line) && isSpace(line[i]) {
			i++
		}
		if i >= len(line) {
			break
		}

		start := i
		inQuotes := false
		escaped := false
		for i < len(line) {
			c := line[i]
			if inQuotes {
				if escaped {
					escaped = false
					i++
					continue
				}
				switch c {
				case '\\':
					escaped = true
				case '"':
					inQuotes = false
				}
				i++
				continue
			}

			if c == '"' {
				inQuotes = true
				i++
				continue
			}
			if isSpace(c) {
				break
			}
			i++
		}

		if inQuotes || escaped {
			return nil, ErrInvalidKey
		}
		fields = append(fields, fieldSpan{text: line[start:i], start: start, end: i})
	}
	return fields, nil
}

func splitOptions(raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}

	options := make([]string, 0, 4)
	start := 0
	inQuotes := false
	escaped := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inQuotes {
			if escaped {
				escaped = false
				continue
			}
			switch c {
			case '\\':
				escaped = true
			case '"':
				inQuotes = false
			}
			continue
		}

		switch c {
		case '"':
			inQuotes = true
		case ',':
			options = append(options, raw[start:i])
			start = i + 1
		}
	}
	if inQuotes || escaped {
		return nil, ErrInvalidKey
	}
	options = append(options, raw[start:])
	return options, nil
}

func isOptionField(field string) bool {
	if strings.ContainsAny(field, "=,") {
		return true
	}

	switch strings.ToLower(field) {
	case "agent-forwarding",
		"cert-authority",
		"no-agent-forwarding",
		"no-port-forwarding",
		"no-pty",
		"no-user-rc",
		"no-x11-forwarding",
		"no-touch-required",
		"port-forwarding",
		"pty",
		"restrict",
		"user-rc",
		"verify-required",
		"x11-forwarding":
		return true
	}
	return false
}

func decodeBlob(encoded string) ([]byte, error) {
	if blob, err := base64.StdEncoding.DecodeString(encoded); err == nil && len(blob) > 0 {
		return blob, nil
	}
	if blob, err := base64.RawStdEncoding.DecodeString(encoded); err == nil && len(blob) > 0 {
		return blob, nil
	}
	return nil, ErrInvalidKey
}

func fingerprintBlob(blob []byte) Fingerprint {
	sum := sha256.Sum256(blob)
	return Fingerprint("SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]))
}

func keyFingerprint(key AuthorizedKey) Fingerprint {
	if key.Fingerprint != "" {
		return key.Fingerprint
	}
	if len(key.Blob) > 0 {
		return fingerprintBlob(key.Blob)
	}
	return ""
}

func fingerprintsEqual(a, b Fingerprint) bool {
	return strings.EqualFold(string(a), string(b))
}

func cloneKey(key AuthorizedKey) AuthorizedKey {
	cloned := key
	if key.Options != nil {
		cloned.Options = make([]string, len(key.Options))
		copy(cloned.Options, key.Options)
	}
	if key.Blob != nil {
		cloned.Blob = make([]byte, len(key.Blob))
		copy(cloned.Blob, key.Blob)
	}
	return cloned
}

func cloneKeys(keys []AuthorizedKey) []AuthorizedKey {
	if keys == nil {
		return nil
	}
	out := make([]AuthorizedKey, len(keys))
	for i, key := range keys {
		out[i] = cloneKey(key)
	}
	return out
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
