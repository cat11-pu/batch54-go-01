# 故障单：邮件头序列化的控制字符拦截、地址列表规范化与折行约束

客服平台上周出了两起报文事故：一起是用户把显示名填成带换行的串，收件端凭空多出一个 X-Evil 头；另一起是主题写满六十个汉字后被按字节硬切，收件端显示成半个乱码字。两起事故的邮件都进了安全审计，必须能给出逐字段的判定依据。两起都落在 gsb/batch54-go-safety-b-14 的 mail_header_composer.go 上：结构化字段进、RFC 5322 报文出，中间不许有任何旁路，每一行都要能被通用邮件客户端原样还原。包名 task，类型名 MailHeader，只用标准库。

对外签名必须逐字一致：
func Compose(msg MailMessage) ([]byte, error)
func ValidateValue(name, value string) error
func ParseAddressList(raw string) ([]MailHeader, error)
func EncodeWord(s string) string
func Fold(line string, limit int) ([]string, error)
func StripBcc(headers []MailHeader) []MailHeader
func FormatAddress(display, addr string) string
func ValidHeaderName(name string) bool
func (m MailMessage) Header(name string) (MailHeader, bool)
func (m MailMessage) EnvelopeRecipients() []MailHeader
func (h MailHeader) String() string

数据结构：MailHeader{Name string, Value string} 既表示一条邮件头，也表示地址列表里的一项，此时 Name 是显示名、Value 是地址本体；MailMessage{Headers []MailHeader, Body string}，Headers 保持调用方给出的顺序。

故障与边界清单：
一、Compose 按 Headers 顺序逐行输出头名、冒号、空格、头值再加 CRLF，全部头写完后补一个空行，随后原样接 Body，不额外追加 CRLF；名为 Bcc 的头一律不写进报文，头名比较不区分大小写。
二、Compose 要求存在 From 且恰好一个地址，缺失返回 ErrMissingFrom，多于一个返回 ErrMultipleFrom。
三、From、To、Cc、Reply-To 这类地址头的值先经 ParseAddressList 重新解析再序列化，多个地址之间用逗号加空格连接，显示名与尖括号之间保留一个空格，没有显示名时只写地址本体，地址本体必须能原样解析回来。
四、ValidateValue 先校验头名，空名或含 token 之外的字符返回 ErrBadHeaderName；再校验值，超过 998 字节返回 ErrValueTooLong。
五、ParseAddressList 支持裸地址、显示名加尖括号、逗号分隔的多地址三种形式，单次超过 100 个地址返回 ErrBadAddress，解析失败也返回 ErrBadAddress，显示名两侧的空白按解析结果归一。
六、EncodeWord 对含非 ASCII 的串产生编码字，形式是等号问号加大写协议名、B 编码与问号结尾，内容为 UTF-8 字节的 base64；纯 ASCII 串原样返回。
七、Fold 把一行按 limit 列折成多行，续行以单个空格开头；limit 小于 20 或大于 998 返回 ErrInvalidLimit；不需要折行时原样返回一行。
八、StripBcc 返回去掉 Bcc 之后的副本，入参切片本身不得被改动，副本与入参共享底层数组同样算失败；MailMessage 的 EnvelopeRecipients 返回全部收件人，含 Bcc。
九、头值与显示名里出现回车、换行、NUL，或上游解码出的百分号零 d 百分号零 a，一律返回 ErrHeaderInjection，不得折行成新头。
十、显示名里带逗号或 at 符号的引号形式必须解析成一个地址；From 出现多个地址必须拒绝，不能按逗号切开。
十一、编码字不得在 UTF-8 字符中间截断，每行不超过 78 列，连续两个编码字之间的分隔空白不得改变解码语义。

验收：tests 目录下 15 条测试全部通过，不得修改或跳过测试、不得按固定输入写死；折行与编码行为自行验证；只做本地实现。

## 运行方式

模块路径：`gsb/batch54-go-safety-b-14`；包名：`task`；实现文件：`mail_header_composer.go`；测试文件：`tests/test_mail_header_composer_test.go`。

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
