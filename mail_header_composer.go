package task

import (
	"encoding/base64"
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

var (
	// ErrHeaderInjection 头值里出现控制字符。
	ErrHeaderInjection = errors.New("header injection")
	// ErrBadHeaderName 头名不是合法 token。
	ErrBadHeaderName = errors.New("bad header name")
	// ErrMultipleFrom From 头里出现多个地址。
	ErrMultipleFrom = errors.New("multiple from addresses")
	// ErrMissingFrom 缺少 From 头。
	ErrMissingFrom = errors.New("missing from header")
	// ErrBadAddress 地址列表无法解析或数量越界。
	ErrBadAddress = errors.New("bad address")
	// ErrInvalidLimit 折行宽度不在允许范围内。
	ErrInvalidLimit = errors.New("invalid fold limit")
	// ErrValueTooLong 头值超过长度上限。
	ErrValueTooLong = errors.New("header value too long")
)

const (
	// MaxValueBytes 单条头值的字节上限。
	MaxValueBytes = 998
	// MaxAddresses 单次解析的地址数量上限。
	MaxAddresses = 100
	// FoldLimit 报文折行的列宽。
	FoldLimit = 78
)

// MailHeader 既表示一条邮件头，也表示地址列表中的一项。
type MailHeader struct {
	Name  string
	Value string
}

// MailMessage 是待序列化的结构化报文。
type MailMessage struct {
	Headers []MailHeader
	Body    string
}

// Compose 把结构化头序列化成 RFC 5322 报文。
func Compose(msg MailMessage) ([]byte, error) {
	var b strings.Builder
	fromSeen := false
	fromCount := 0
	for _, h := range msg.Headers {
		if strings.EqualFold(h.Name, "Bcc") {
			continue
		}
		if err := ValidateValue(h.Name, h.Value); err != nil {
			return nil, err
		}
		value := h.Value
		if isAddressHeader(h.Name) {
			addrs, err := ParseAddressList(h.Value)
			if err != nil {
				return nil, err
			}
			if strings.EqualFold(h.Name, "From") {
				fromSeen = true
				fromCount += len(addrs)
				if fromCount > 1 {
					return nil, ErrMultipleFrom
				}
			}
			parts := make([]string, len(addrs))
			for i, a := range addrs {
				parts[i] = FormatAddress(a.Name, a.Value)
			}
			value = strings.Join(parts, ", ")
		}
		b.WriteString(h.Name)
		b.WriteString(": ")
		b.WriteString(value)
		b.WriteString("\r\n")
	}
	if !fromSeen || fromCount == 0 {
		return nil, ErrMissingFrom
	}
	b.WriteString("\r\n")
	b.WriteString(msg.Body)
	return []byte(b.String()), nil
}

func isAddressHeader(name string) bool {
	switch strings.ToLower(name) {
	case "from", "to", "cc", "reply-to":
		return true
	}
	return false
}

func hasInjection(s string) bool {
	return strings.ContainsAny(s, "\r\n\x00")
}

// ValidateValue 校验一条头的名字与值。
func ValidateValue(name, value string) error {
	if !ValidHeaderName(name) {
		return ErrBadHeaderName
	}
	if hasInjection(value) {
		return ErrHeaderInjection
	}
	if len(value) > MaxValueBytes {
		return ErrValueTooLong
	}
	return nil
}

// ParseAddressList 解析原始地址列表。
func ParseAddressList(raw string) ([]MailHeader, error) {
	if hasInjection(raw) {
		return nil, ErrHeaderInjection
	}
	list, err := mail.ParseAddressList(raw)
	if err != nil {
		return nil, ErrBadAddress
	}
	if len(list) > MaxAddresses {
		return nil, ErrBadAddress
	}
	out := make([]MailHeader, 0, len(list))
	for _, a := range list {
		out = append(out, MailHeader{Name: a.Name, Value: a.Address})
	}
	return out, nil
}

// EncodeWord 把非 ASCII 文本编码成 encoded-word。
func EncodeWord(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	// 每个编码字不超过 78 列：前缀 10 列 + 后缀 2 列，
	// base64 载荷最多 64 列即 48 字节，且不在 UTF-8 字符中间截断。
	const maxPayload = 48
	var words []string
	var buf []byte
	flush := func() {
		if len(buf) == 0 {
			return
		}
		words = append(words, "=?UTF-8?B?"+base64.StdEncoding.EncodeToString(buf)+"?=")
		buf = buf[:0]
	}
	for _, r := range s {
		n := utf8.RuneLen(r)
		if len(buf)+n > maxPayload {
			flush()
		}
		var tmp [utf8.UTFMax]byte
		utf8.EncodeRune(tmp[:], r)
		buf = append(buf, tmp[:n]...)
	}
	flush()
	// 相邻编码字之间的空白在解码时被忽略，不改变语义。
	return strings.Join(words, " ")
}

// Fold 按给定列宽折行。
func Fold(line string, limit int) ([]string, error) {
	if limit < 20 || limit > 998 {
		return nil, ErrInvalidLimit
	}
	runes := []rune(line)
	if len(runes) <= limit {
		return []string{line}, nil
	}
	var lines []string
	pos := 0
	first := true
	for pos < len(runes) {
		width := limit
		prefix := ""
		if !first {
			width = limit - 1
			prefix = " "
		}
		rest := runes[pos:]
		if len(rest) <= width {
			lines = append(lines, prefix+string(rest))
			break
		}
		chunk := rest[:width]
		breakAt := -1
		for i := len(chunk) - 1; i > 0; i-- {
			if chunk[i] == ' ' {
				breakAt = i
				break
			}
		}
		if breakAt > 0 {
			lines = append(lines, prefix+string(rest[:breakAt]))
			pos += breakAt + 1
		} else {
			// 没有可折的空格，按 rune 边界硬切，绝不切断 UTF-8 字符。
			lines = append(lines, prefix+string(chunk))
			pos += width
		}
		first = false
	}
	return lines, nil
}

// StripBcc 返回去掉 Bcc 之后的副本。
func StripBcc(headers []MailHeader) []MailHeader {
	if headers == nil {
		return nil
	}
	out := make([]MailHeader, 0, len(headers))
	for _, h := range headers {
		if strings.EqualFold(h.Name, "Bcc") {
			continue
		}
		out = append(out, h)
	}
	return out
}

// FormatAddress 按显示名加尖括号的形式输出一个地址。
func FormatAddress(display, addr string) string {
	if display == "" {
		return addr
	}
	d := display
	if !isASCII(d) {
		d = EncodeWord(d)
	} else if needsQuote(d) {
		r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
		d = `"` + r.Replace(d) + `"`
	}
	return d + " <" + addr + ">"
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func needsQuote(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' {
			continue
		}
		if !isAtext(c) {
			return true
		}
	}
	return false
}

func isAtext(c byte) bool {
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
		return true
	}
	return strings.IndexByte("!#$%&'*+-/=?^_`{|}~", c) >= 0
}

// ValidHeaderName 报告头名是否是合法 token。
func ValidHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 33 || c > 126 || c == ':' {
			return false
		}
	}
	return true
}

// Header 返回指定名字的第一条头。
func (m MailMessage) Header(name string) (MailHeader, bool) {
	for _, h := range m.Headers {
		if strings.EqualFold(h.Name, name) {
			return h, true
		}
	}
	return MailHeader{}, false
}

// EnvelopeRecipients 返回全部收件人，含 Bcc。
func (m MailMessage) EnvelopeRecipients() []MailHeader {
	var out []MailHeader
	for _, h := range m.Headers {
		switch strings.ToLower(h.Name) {
		case "to", "cc", "bcc":
			addrs, err := ParseAddressList(h.Value)
			if err != nil {
				continue
			}
			out = append(out, addrs...)
		}
	}
	return out
}

// String 返回 Name 冒号空格 Value 的形式。
func (h MailHeader) String() string { return h.Name + ": " + h.Value }
