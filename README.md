# 混响早期反射抽头网络的拓扑与延迟线

## 题面

客户验收时把同一套房间参数导入了两遍：一次听感正常，另一次所有反射都比画面晚了半截，换上的新声源在撤走之后还会残留一小段尾音。回放记录指向早期反射抽头网络：块中途重建拓扑时在途的尾音被直接清空，零延迟抽头被当成第二份干声重复叠加，声源发送量也没有在块边界上结算。工程在 gsb/batch54-go-game-c-03 的 early_reflection_taps.go 里，类型是 ReflectionTap，包名 task，导出面已经定好，需要把行为补齐。

关键导出面如下：

```go
func NewReflectionTap() *ReflectionTap
func (t *ReflectionTap) SetRoom(spec RoomSpec) error
func (t *ReflectionTap) SetSampleRate(rate int) error
func (t *ReflectionTap) AddSource(id string, send float64) error
func (t *ReflectionTap) RemoveSource(id string) error
func (t *ReflectionTap) Render(in, out []float32) error
func (t *ReflectionTap) TapCount() int
func (t *ReflectionTap) SourceCount() int
func (t *ReflectionTap) Sources() []string
func (t *ReflectionTap) Reset() error
func (t *ReflectionTap) Snapshot() TapSnapshot
func (t *ReflectionTap) Restore(s TapSnapshot) error
```

现场确认的行为清单：

一、房间的长宽高都以米为单位，必须落在 0 到 100 之间且不能为 0，否则返回 ErrRoomSpec；预延迟允许 0 到 200 毫秒，超出返回 ErrRoomSpec。

二、抽头数给 0 时按 8 个生成，显式取值必须在 1 到 64 之间，越界返回 ErrTapCount，TapCount 只统计当前拓扑里真正生效的抽头。

三、采样率允许 8000 到 192000，越界返回 ErrSampleRate；房间和采样率都就绪之前调用 Render 返回 ErrNotConfigured。

四、预延迟样本数是 round(PredelayMS 乘以 rate 除以 1000)；第 k 个抽头（k 从 0 开始）在此基础上再加 round(2 乘 k 乘 dmin 乘 rate 除以 343)，dmin 取房间最小边长，声速按 343 米每秒。

五、抽头增益等于所有声源发送量之和乘以 Absorption 的 k+1 次方；Absorption 必须落在 0 到 1 之间且不能为 0，给 0 时按 0.5 处理，越界返回 ErrRoomSpec。

六、单个抽头的总延迟超过 200 毫秒时该抽头直接丢弃，不参与渲染也不计入 TapCount。

七、AddSource 的 id 不能为空，否则返回 ErrInvalidSourceID；发送量必须在 0 到 1 之间，否则返回 ErrSendRange；同一个 id 重复注册返回 ErrDuplicateSource。

八、RemoveSource 对未知 id 返回 ErrUnknownSource；移除成功后该声源从下一块的混响贡献里消失，直达声不受影响。

九、Render 的输出等于未延迟的干声加上各抽头延迟信号的加权和，输入与输出切片必须等长且非空，否则返回 ErrBlockMismatch；延迟线跨块保留，块与块之间的样本必须连续。

十、房间或采样率变更只允许在块边界原子生效，旧拓扑里还在延迟线中的尾音必须原样保留；正在处理的这一块仍然按旧拓扑和旧延迟线出结果。

十一、零延迟抽头（k 为 0 且预延迟为 0）要和干声在同一采样点上叠加，不能因为它延迟为零就当成第二份干声单独计入。

十二、快照包含全部延迟线内容与待切换的拓扑，恢复时版本不符返回 ErrSnapshotVersion；恢复后继续渲染的结果必须和快照时刻一致。

硬约束：配置可能来自另一条协程，Render 单线程推进延迟线，两者不能同时修改同一份拓扑，切换只发生在块边界；抽头数上限 64、单抽头延迟上限 200 毫秒是硬上限，超出必须裁掉而不是截断成别的值；单块渲染只能按样本线性推进，禁止在块内重新排序抽头或分配和块长无关的大对象。

验收：go test ./... 的 15 条用例必须全部通过，不许改测试、不许跳过、不许按固定输入写死；并发切换与快照恢复自行验证，只做本地实现，不引入任何外部依赖。

## 模块与运行方式

- 模块路径：`gsb/batch54-go-game-c-03`
- 包名：`task`
- 源码文件：`early_reflection_taps.go`
- 测试目录：`tests/`

在包根目录（本 README 所在目录）执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
