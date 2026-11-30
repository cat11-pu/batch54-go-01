# 故障单：响应状态行与头部的构造：CR/LF/NUL 拒绝、多值 Set-Cookie 独立与 obs-fold 禁止

网关侧上周收到两起登录态丢失的投诉：一起是上游 Location 里混进了编码后的回车换行，浏览器收到了两个 Set-Cookie；另一起是两个 Cookie 被逗号合成一条，浏览器只认第一个。响应头是最后一层防线，任何一条未经校验的字节都不该出现在线上，网关会把这份报文直接拼到连接上，格式错一个字节客户端就会断连。根因都在 gsb/batch54-go-safety-b-15 的 response_header_composer.go：响应头必须从结构化字段生成，逐项校验后再落盘。包名 task，类型名 HeaderLine，只用标准库。

对外签名必须逐字一致：
func NewResponse(status int, reason string) (*Response, error)
func (r *Response) Set(name, value string) error
func (r *Response) AddCookie(c Cookie) error
func (r *Response) HeaderLines() ([]HeaderLine, error)
func (r *Response) WriteTo(w io.Writer) (int64, error)
func ValidateToken(s string) error
func (r *Response) Status() int
func (r *Response) Reason() string
func (r *Response) Del(name string) error
func (r *Response) Len() int
func (r *Response) Reset()
func (h HeaderLine) String() string
func (c Cookie) String() string

数据结构：HeaderLine{Name string, Value string}；Cookie{Name string, Value string, Path string, Domain string, MaxAge int, HttpOnly bool, Secure bool}；Response 由你按题意定义，构造器由单个请求协程持有，不要求并发安全。

故障与边界清单：
一、NewResponse 的状态码限定在 100 到 599，越界返回 ErrInvalidStatus，状态码只按整数处理。
二、reason 不能为空、不超过 64 字节，只允许可打印 ASCII、空格与水平制表符，否则返回 ErrIllegalReason；reason 只出现在状态行，不参与头行输出。
三、Set 的头名按 RFC 7230 的 token 规则校验，空名或含 token 之外的字符返回 ErrIllegalHeaderName；头值只允许可打印 ASCII 与水平制表符、不超过 1024 字节，否则返回 ErrIllegalHeaderValue，通过校验的值原样保存不做裁剪。
四、重复的头一律返回 ErrDuplicateHeader；Set-Cookie 只能由 AddCookie 产生，不能通过 Set 直接写入，头名比较不区分大小写。
五、头数上限 64，头区总字节上限 8192，超出分别返回 ErrHeaderLimit 与 ErrResponseTooLarge，两个上限都在 Set 与 AddCookie 时立即判定。
六、HeaderLines 按 Set 的先后输出，Cookie 以 Set-Cookie 行追加在最后，每个 Cookie 一行，Cookie 之间保持追加顺序；返回值是副本，改动不影响响应对象。
七、WriteTo 先写协议版本、空格、状态码、空格、reason 与 CRLF，再逐行写头，最后补一个 CRLF，返回写入的字节数，写失败返回错误并照实返回已写出的字节数。
八、Del 删除指定头且对不存在的头返回 nil，保持幂等；Len 返回已 Set 的头数量，不含 Cookie；Reset 清空头与 Cookie，但保留状态码与 reason，重置后可以继续复用同一个构造器。
九、HeaderLine 的 String 返回头名冒号空格头值；Cookie 的 String 依次输出键值对、Path、Domain、Max-Age、HttpOnly、Secure，用分号加空格分隔，空属性一律不输出。
十、任意头值里的回车、换行、NUL，以及上游解码出的编码换行，必须直接返回 ErrIllegalHeaderValue，不能靠下游裁剪兜底，值位置的校验必须在写入前完成。
十一、reason 里出现回车换行返回 ErrIllegalReason，头名里出现空格或冒号返回 ErrIllegalHeaderName，防止响应拆分与头名混淆。
十二、多个 Set-Cookie 必须各自成行、不得用逗号合并；Content-Length 重复必须拒绝，不能后写覆盖先写。

验收：tests 目录下 15 条测试全部通过，不得修改或跳过测试、不得按固定输入写死；顺序与上限行为自行验证；只做本地实现。

## 运行方式

模块路径：`gsb/batch54-go-safety-b-15`；包名：`task`；实现文件：`response_header_composer.go`；测试文件：`tests/test_response_header_composer_test.go`。

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
