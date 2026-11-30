package task

import (
	"errors"
	"io"
	"strconv"
	"strings"
)

var (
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
func NewResponse(status int, reason string) (*Response, error) {
	if status < 100 || status > 599 {
		return nil, ErrInvalidStatus
	}
	if err := validateReason(reason); err != nil {
		return nil, err
	}
	return &Response{status: status, reason: reason}, nil
}

// Set 写入一条头。
func (r *Response) Set(name, value string) error {
	if err := ValidateToken(name); err != nil {
		return err
	}
	if equalFold(name, "Set-Cookie") {
		return ErrDuplicateHeader
	}
	for _, header := range r.headers {
		if equalFold(header.Name, name) {
			return ErrDuplicateHeader
		}
	}
	if len(r.headers)+len(r.cookies) >= MaxHeaders {
		return ErrHeaderLimit
	}
	if err := validateHeaderValue(value); err != nil {
		return err
	}
	if r.headerBytes()+headerLineBytes(name, value) > MaxHeaderBytes {
		return ErrResponseTooLarge
	}
	r.headers = append(r.headers, HeaderLine{Name: name, Value: value})
	return nil
}

// AddCookie 追加一个 Set-Cookie。
func (r *Response) AddCookie(c Cookie) error {
	if len(r.headers)+len(r.cookies) >= MaxHeaders {
		return ErrHeaderLimit
	}
	if err := validateCookie(c); err != nil {
		return err
	}
	if r.headerBytes()+headerLineBytes("Set-Cookie", c.String()) > MaxHeaderBytes {
		return ErrResponseTooLarge
	}
	r.cookies = append(r.cookies, c)
	return nil
}

// HeaderLines 返回按顺序排列的头行副本。
func (r *Response) HeaderLines() ([]HeaderLine, error) {
	lines := make([]HeaderLine, 0, len(r.headers)+len(r.cookies))
	seen := make(map[string]struct{}, len(r.headers)+len(r.cookies))
	for _, header := range r.headers {
		if err := ValidateToken(header.Name); err != nil {
			return nil, err
		}
		if equalFold(header.Name, "Set-Cookie") {
			return nil, ErrDuplicateHeader
		}
		key := strings.ToLower(header.Name)
		if _, ok := seen[key]; ok {
			return nil, ErrDuplicateHeader
		}
		seen[key] = struct{}{}
		if err := validateHeaderValue(header.Value); err != nil {
			return nil, err
		}
		lines = append(lines, header)
	}
	if len(r.headers)+len(r.cookies) > MaxHeaders {
		return nil, ErrHeaderLimit
	}
	for _, cookie := range r.cookies {
		if err := validateCookie(cookie); err != nil {
			return nil, err
		}
		value := cookie.String()
		if err := validateHeaderValue(value); err != nil {
			return nil, err
		}
		lines = append(lines, HeaderLine{Name: "Set-Cookie", Value: value})
	}
	if r.headerBytes() > MaxHeaderBytes {
		return nil, ErrResponseTooLarge
	}
	return lines, nil
}

// WriteTo 把状态行与头写入 w，返回写入的字节数。
func (r *Response) WriteTo(w io.Writer) (int64, error) {
	lines, err := r.HeaderLines()
	if err != nil {
		return 0, err
	}

	var written int64
	write := func(s string) error {
		n, err := w.Write([]byte(s))
		written += int64(n)
		if err != nil {
			return err
		}
		if n != len(s) {
			return io.ErrShortWrite
		}
		return nil
	}

	statusLine := "HTTP/1.1 " + strconv.Itoa(r.status) + " " + r.reason + "\r\n"
	if err := write(statusLine); err != nil {
		return written, err
	}
	for _, line := range lines {
		if err := write(line.String() + "\r\n"); err != nil {
			return written, err
		}
	}
	if err := write("\r\n"); err != nil {
		return written, err
	}
	return written, nil
}

// ValidateToken 校验 RFC 7230 的 token。
func ValidateToken(s string) error {
	if s == "" {
		return ErrIllegalHeaderName
	}
	for i := 0; i < len(s); i++ {
		if !isTokenChar(s[i]) {
			return ErrIllegalHeaderName
		}
	}
	return nil
}

// Status 返回状态码。
func (r *Response) Status() int {
	return r.status
}

// Reason 返回 reason。
func (r *Response) Reason() string {
	return r.reason
}

// Del 删除一条头，对不存在的头返回 nil。
func (r *Response) Del(name string) error {
	if err := ValidateToken(name); err != nil {
		return err
	}
	for i, header := range r.headers {
		if equalFold(header.Name, name) {
			r.headers = append(r.headers[:i], r.headers[i+1:]...)
			return nil
		}
	}
	return nil
}

// Len 返回已 Set 的头数量，不含 Cookie。
func (r *Response) Len() int {
	return len(r.headers)
}

// Reset 清空头与 Cookie，保留状态码与 reason。
func (r *Response) Reset() {
	r.headers = nil
	r.cookies = nil
}

// String 返回头名冒号空格头值。
func (h HeaderLine) String() string {
	return h.Name + ": " + h.Value
}

// String 返回 Set-Cookie 的属性串。
func (c Cookie) String() string {
	parts := make([]string, 0, 6)
	parts = append(parts, c.Name+"="+c.Value)
	if c.Path != "" {
		parts = append(parts, "Path="+c.Path)
	}
	if c.Domain != "" {
		parts = append(parts, "Domain="+c.Domain)
	}
	if c.MaxAge != 0 {
		parts = append(parts, "Max-Age="+strconv.Itoa(c.MaxAge))
	}
	if c.HttpOnly {
		parts = append(parts, "HttpOnly")
	}
	if c.Secure {
		parts = append(parts, "Secure")
	}
	return strings.Join(parts, "; ")
}

func validateReason(reason string) error {
	if reason == "" || len(reason) > MaxReasonBytes {
		return ErrIllegalReason
	}
	for i := 0; i < len(reason); i++ {
		if !isValueChar(reason[i]) {
			return ErrIllegalReason
		}
	}
	if hasEncodedCRLF(reason) {
		return ErrIllegalReason
	}
	return nil
}

func validateHeaderValue(value string) error {
	if len(value) > MaxHeaderValueBytes {
		return ErrIllegalHeaderValue
	}
	for i := 0; i < len(value); i++ {
		if !isValueChar(value[i]) {
			return ErrIllegalHeaderValue
		}
	}
	if hasEncodedCRLF(value) {
		return ErrIllegalHeaderValue
	}
	return nil
}

func validateCookie(c Cookie) error {
	if err := ValidateToken(c.Name); err != nil {
		return err
	}
	for _, value := range []string{c.Value, c.Path, c.Domain} {
		if err := validateCookieField(value); err != nil {
			return err
		}
	}
	if err := validateHeaderValue(c.String()); err != nil {
		return err
	}
	return nil
}

func validateCookieField(value string) error {
	for i := 0; i < len(value); i++ {
		if !isValueChar(value[i]) {
			return ErrIllegalHeaderValue
		}
		switch value[i] {
		case ';', ',':
			return ErrIllegalHeaderValue
		}
	}
	if hasEncodedCRLF(value) {
		return ErrIllegalHeaderValue
	}
	return nil
}

func isValueChar(c byte) bool {
	return c == '\t' || (c >= 0x20 && c <= 0x7e)
}

func isTokenChar(c byte) bool {
	switch {
	case c >= '0' && c <= '9':
		return true
	case c >= 'A' && c <= 'Z':
		return true
	case c >= 'a' && c <= 'z':
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func hasEncodedCRLF(s string) bool {
	for i := 0; i+2 < len(s); i++ {
		if s[i] != '%' || s[i+1] != '0' {
			continue
		}
		switch s[i+2] {
		case 'a', 'A', 'd', 'D', '0':
			return true
		}
	}
	return false
}

func headerLineBytes(name, value string) int {
	return len(name) + len(": ") + len(value) + len("\r\n")
}

func (r *Response) headerBytes() int {
	total := 0
	for _, header := range r.headers {
		total += headerLineBytes(header.Name, header.Value)
	}
	for _, cookie := range r.cookies {
		total += headerLineBytes("Set-Cookie", cookie.String())
	}
	return total
}
