# 帧级色彩元数据驱动的 YUV 到 RGB 转换

## 题面

点播平台上线一批老片后发现两种怪现象：同一条片子里偶尔闪过一帧偏亮的灰底，像把黑电平抬高了一截；另一个频道换镜头时整段色彩突然偏绿，而且偏色只出现在镜头切换的那一帧，下一帧又恢复正常。回放记录显示，色彩解析在帧中途就替换了矩阵，full 范围的素材被套上了 limited 的抬升公式，未注册的 primaries 组合也没有走兜底档位。工程在 gsb/batch54-go-game-c-06 的 color_matrix_resolver.go 里，类型是 ColorMatrix，包名 task，导出面已经定好，需要把行为补齐。

关键导出面如下：

```go
func NewColorMatrix() *ColorMatrix
func (m *ColorMatrix) RegisterProfile(p ColorProfile) error
func (m *ColorMatrix) BeginFrame(id uint32) error
func (m *ColorMatrix) Resolve(meta FrameMeta) (ColorMatrix, Range, error)
func (m *ColorMatrix) ConvertBlock(y, u, v, dst []uint8) error
func (m *ColorMatrix) SetCacheCapacity(n int) error
func (m *ColorMatrix) Stats() ResolverStats
func (m *ColorMatrix) CurrentFrame() uint32
func (m *ColorMatrix) CachedProfiles() int
func (m *ColorMatrix) Reset() error
func (m *ColorMatrix) Snapshot() ResolverSnapshot
func (m *ColorMatrix) Restore(s ResolverSnapshot) error
```

现场确认的行为清单：

一、RegisterProfile 的 primaries 只认 BT709、BT601、BT2020，transfer 只认 SDR、HLG、PQ，未知取值返回 ErrInvalidProfile；同一组合重复注册返回 ErrDuplicateProfile；标了 Fallback 的档位作为未注册组合的兜底。

二、BeginFrame 的帧号必须严格递增，重复或回退返回 ErrFrameOrder；第一帧从当前帧号加一开始，CurrentFrame 返回最近一次成功推进的帧号。

三、Resolve 必须在 BeginFrame 之后调用，否则返回 ErrNoFrame；没有注册过对应组合且没有兜底档位时返回 ErrUnregistered，走兜底时让 Fallbacks 计数加一。

四、矩阵缓存按 primaries、transfer、range 三元键控，容量 1 到 64，SetCacheCapacity 越界返回 ErrCacheCapacity；命中记 Hits，未命中记 Misses，容量满时淘汰最早条目并记 Evictions，Cached 是当前条目数。

五、limited 范围先把亮度按 Y 减 16 再乘 255 除以 219 展开，两个色度按减 128 再乘 255 除以 224 展开；full 范围直接取 Y、U 减 128、V 减 128，不允许对 full 素材套用抬升公式。

六、矩阵按 primaries 取系数：BT601 的 Kr 是 0.299、Kb 是 0.114，BT709 的 Kr 是 0.2126、Kb 是 0.0722，BT2020 的 Kr 是 0.2627、Kb 是 0.0593；R 等于 Y 加两倍一减 Kr 的积乘 Cr，B 等于 Y 加两倍一减 Kb 的积乘 Cb，G 由亮度减 Kr 乘 R 减 Kb 乘 B 再除以一减 Kr 减 Kb 得到。

七、结果按四舍五入取整并裁到 0 到 255，dst 按 RGB 交错三字节写入，长度必须是亮度长度的三倍，三个输入切片必须等长，否则返回 ErrBlockShape。

八、limited 范围下 Y 等于 16 必须映射到 0，Y 等于 235 必须映射到 255；full 范围下 Y 等于多少就输出多少，不允许出现偏移。

九、转换必须用整数定点完成，同一份输入重复转换必须逐字节一致，不允许出现逐帧漂移。

十、当前帧还没做过 ConvertBlock 时，Resolve 的元数据立即对本帧生效；本帧已经开始转换之后到达的新元数据只登记为待生效，Resolve 仍返回当前帧的矩阵与范围，直到下一次 BeginFrame 才切换。

十一、快照包含缓存内容、各类计数与当前帧矩阵，恢复时版本不符返回 ErrSnapshotVersion；恢复之后 CachedProfiles 与 Stats 必须回到快照时刻的取值。

十二、ConvertBlock 必须使用当前帧已生效的矩阵，不允许在转换内部重新解析元数据；未注册组合在 Resolve 阶段就要被拦下。

硬约束：同一帧内矩阵只允许在帧边界切换，转换与元数据更新并发时不能出现半生效的矩阵；缓存容量是硬上限，超过必须淘汰而不是无界增长；单块转换只允许按样本一次线性扫描，禁止在块内重建矩阵或分配与块长无关的大对象。

验收：go test ./... 的 15 条用例必须全部通过，不许改测试、不许跳过、不许按固定输入写死；帧边界切换与恢复场景自行验证，只做本地实现，不引入任何外部依赖。

## 模块与运行方式

- 模块路径：`gsb/batch54-go-game-c-06`
- 包名：`task`
- 源码文件：`color_matrix_resolver.go`
- 测试目录：`tests/`

在包根目录（本 README 所在目录）执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
