# 故障单：反序列化入口到危险汇点的可达 gadget 链枚举与最小链见证

凌晨两点，蓝队把两份反序列化体检报告并排贴在值班群里：一份写着未发现可利用链，另一份附了三条已经人工打通的利用链，要求解释这个矛盾。追到 gsb/batch54-go-safety-b-11 这个包的 serde_sink_reachability.go，问题很清楚：类型方法图刚建好，搜索就被两个互相调用的方法带进死循环，扩展预算一耗尽又把已经找到的链整批丢掉，调用方看到的就是一片空白。这份报告要直接进漏洞库，链的长度、入口位置和汇点级别都会影响修复优先级，现在把这套图的构建、枚举与见证补齐。只动这一个文件，包名 task，类型名 GadgetHop，标准库以外不引入任何依赖。

对外签名必须逐字一致：
func BuildGraph(entries []Entry, gadgets []Gadget, sinks []Sink) (*Graph, error)
func (g *Graph) FindChains(maxDepth int) ([]Chain, error)
func Witness(chain Chain) []GadgetHop
func Severity(chain Chain) Level
func Dedup(chains []Chain) []Chain
func (g *Graph) Partial() bool
func (g *Graph) NodeCount() int
func (g *Graph) EdgeCount() int
func (g *Graph) Entries() []Entry
func (g *Graph) Sinks() []Sink
func (l Level) String() string

节点统一写成 GadgetHop{Type, Method, Signature}；Entry{Hop GadgetHop} 表示反序列化入口；Gadget{From, To GadgetHop} 是一条调用边；Sink{Hop GadgetHop, Kind string} 是危险汇点；Chain{Entry GadgetHop, Hops []GadgetHop, Sink Sink} 是一条链，Hops 首元素等于 Entry、末元素等于 Sink.Hop；Level 是 int 枚举，取 LevelLow、LevelMedium、LevelHigh、LevelCritical。

故障与边界清单：
一、BuildGraph 遇到入口缺 Type 或 Method 返回 ErrInvalidEntry，边的任一端缺 Type 或 Method 返回 ErrInvalidGadget，汇点缺 Type、Method 或 Kind 返回 ErrInvalidSink，校验失败时不得留下半成品图。
二、入口、边、汇点都按类型、方法、签名三元组去重；NodeCount 返回去重后出现过的不同节点数，取入口、边两端、汇点的并集，同一节点在多个位置重复出现只算一次；EdgeCount 返回去重后的边数。
三、Entries、Sinks 与 Witness 都返回副本，调用方改动返回值不得影响图或链内部的数据。
四、maxDepth 指链上调用边的最大条数，按边数而不是节点数计算，入口直连汇点算一跳；maxDepth 小于等于零返回 ErrInvalidDepth；没有任何链到达汇点时返回空切片和 nil，不能报错。
五、多条链按边数升序返回，边数相同再按入口的 Type、Method、Signature 依次比较字典序。
六、Dedup 按入口三元组加汇点三元组与 Kind 去重，同一组只保留边数最少的一条，输出按各组首次出现的先后排列。
七、Severity 按汇点 Kind 定级：exec 为 LevelCritical，file_write 为 LevelHigh，reflect_call 为 LevelMedium，其它为 LevelLow；Level.String 分别返回 low、medium、high、critical，未知取值返回 unknown。
八、图构建完成后不可变，搜索期间不得增删节点或边，也不接受调用方在搜索阶段追加数据，同一张图重复调用 FindChains 结果保持一致。
九、A 调 B、B 又调回 A 这类环必须在访问集内终止，访问集按节点三元组记录，同一节点在本条链里只出现一次，环本身不算抵达汇点，不能被当作链上报。
十、同名方法挂在不同接收者或不同参数上时必须当成不同节点，重载各占一个节点，不能按方法名合并，从而制造假链或漏掉真链。
十一、单入口扩展次数上限一万、链深上限十二，超出时把 Partial 置为真，并保留已经抵达汇点的最短链，不能静默返回空；预算按单入口单独计算，各入口互不占用。

验收：tests 目录下 15 条测试全部通过，不得修改或跳过测试、不得按固定输入写死；并发与预算行为自行验证；只做本地实现。

## 运行方式

模块路径：`gsb/batch54-go-safety-b-11`；包名：`task`；实现文件：`serde_sink_reachability.go`；测试文件：`tests/test_serde_sink_reachability_test.go`。

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
