package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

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
func Compose(msg MailMessage) ([]byte, error) { return nil, errNotImplemented }

// ValidateValue 校验一条头的名字与值。
func ValidateValue(name, value string) error { return errNotImplemented }

// ParseAddressList 解析原始地址列表。
func ParseAddressList(raw string) ([]MailHeader, error) { return nil, errNotImplemented }

// EncodeWord 把非 ASCII 文本编码成 encoded-word。
func EncodeWord(s string) string { return "" }

// Fold 按给定列宽折行。
func Fold(line string, limit int) ([]string, error) { return nil, errNotImplemented }

// StripBcc 返回去掉 Bcc 之后的副本。
func StripBcc(headers []MailHeader) []MailHeader { return nil }

// FormatAddress 按显示名加尖括号的形式输出一个地址。
func FormatAddress(display, addr string) string { return "" }

// ValidHeaderName 报告头名是否是合法 token。
func ValidHeaderName(name string) bool { return false }

// Header 返回指定名字的第一条头。
func (m MailMessage) Header(name string) (MailHeader, bool) { return MailHeader{}, false }

// EnvelopeRecipients 返回全部收件人，含 Bcc。
func (m MailMessage) EnvelopeRecipients() []MailHeader { return nil }

// String 返回 Name 冒号空格 Value 的形式。
func (h MailHeader) String() string { return "" }
