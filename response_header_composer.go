package task

import (
	"errors"
	"io"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrIllegalHeaderValue 头值里出现不允许的字节或长度越界。
	ErrIllegalHeaderValue = errors.New("illegal header value")
	// ErrIllegalHeaderName 头名不是合法 token。
	ErrIllegalHeaderName = errors.New("illegal header name")
	// ErrIllegalReason 状态行 reason 不合法。
	ErrIllegalReason = errors.New("illegal reason phrase")
	// ErrInvalidStatus 状态码越界。
	ErrInvalidStatus = errors.New("invalid status code")
	// ErrDuplicateHeader 重复写入了不允许重复的头。
	ErrDuplicateHeader = errors.New("duplicate header")
	// ErrHeaderLimit 头数量超过上限。
	ErrHeaderLimit = errors.New("header limit exceeded")
	// ErrResponseTooLarge 头区总字节超过上限。
	ErrResponseTooLarge = errors.New("response headers too large")
)

const (
	// MaxHeaders 单响应允许的头数量上限。
	MaxHeaders = 64
	// MaxHeaderBytes 头区总字节上限。
	MaxHeaderBytes = 8192
	// MaxHeaderValueBytes 单条头值的字节上限。
	MaxHeaderValueBytes = 1024
	// MaxReasonBytes 状态行 reason 的字节上限。
	MaxReasonBytes = 64
)

// HeaderLine 是一条序列化后的头。
type HeaderLine struct {
	Name  string
	Value string
}

// Cookie 是待写入 Set-Cookie 的结构化字段。
type Cookie struct {
	Name     string
	Value    string
	Path     string
	Domain   string
	MaxAge   int
	HttpOnly bool
	Secure   bool
}

// Response 由单个请求协程持有，负责生成响应头。
type Response struct {
	status  int
	reason  string
	headers []HeaderLine
	cookies []Cookie
}

// NewResponse 校验状态码与 reason 并创建响应构造器。
func NewResponse(status int, reason string) (*Response, error) { return nil, errNotImplemented }

// Set 写入一条头。
func (r *Response) Set(name, value string) error { return errNotImplemented }

// AddCookie 追加一个 Set-Cookie。
func (r *Response) AddCookie(c Cookie) error { return errNotImplemented }

// HeaderLines 返回按顺序排列的头行副本。
func (r *Response) HeaderLines() ([]HeaderLine, error) { return nil, errNotImplemented }

// WriteTo 把状态行与头写入 w，返回写入的字节数。
func (r *Response) WriteTo(w io.Writer) (int64, error) { return 0, errNotImplemented }

// ValidateToken 校验 RFC 7230 的 token。
func ValidateToken(s string) error { return errNotImplemented }

// Status 返回状态码。
func (r *Response) Status() int { return 0 }

// Reason 返回 reason。
func (r *Response) Reason() string { return "" }

// Del 删除一条头，对不存在的头返回 nil。
func (r *Response) Del(name string) error { return errNotImplemented }

// Len 返回已 Set 的头数量，不含 Cookie。
func (r *Response) Len() int { return 0 }

// Reset 清空头与 Cookie，保留状态码与 reason。
func (r *Response) Reset() {}

// String 返回头名冒号空格头值。
func (h HeaderLine) String() string { return "" }

// String 返回 Set-Cookie 的属性串。
func (c Cookie) String() string { return "" }
