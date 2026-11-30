# batch54-go-game-b-06

- 模块路径：`gsb/batch54-go-game-b-06`
- 包名：`task`
- 源文件：`bloom_mip_chain.go`

## 故障单

HDR 过场里高光溢出成一块死白，夜景霓虹外面一圈发灰；美术把同一份 HDR 图放到更高分辨率后泛光整块糊掉，检查发现最低一级还被继续对半切分到 1 乘 1；同一份素材换窗口尺寸后整条链只剩前两级有效，脏污贴图叠上去高光又被整体压暗。定位到 gsb/batch54-go-game-b-06 的 bloom_mip_chain.go，对外类型 BloomLevel，包名 task，需要补齐亮度提取、多级降采样、升采样合成与脏污遮罩。

对外签名必须与下列写法逐字一致：

func NewBloomLevel(cfg BloomConfig) *BloomLevel
func (b *BloomLevel) Extract(src HDRImage, threshold, knee float64) error
func (b *BloomLevel) Downsample(level int) error
func (b *BloomLevel) Upsample(level int, weight float64)
func (b *BloomLevel) Composite() HDRImage
func (b *BloomLevel) SetDirt(mask []float32)
func (b *BloomLevel) Energy() float64
func (b *BloomLevel) Reset()
func (b *BloomLevel) LevelCount() int
func (b *BloomLevel) Level(i int) HDRImage
func (b *BloomLevel) Stats() BloomStats

故障单列出的行为与边界：

1. 构造缺省级数 6；Extract 要求图像宽高为正且像素数为宽乘高乘三，否则返回 ErrImageSize；阈值非负否则返回 ErrThreshold；膝区必须落在零到阈值之间否则返回 ErrKnee。
2. 亮度按 0.2126、0.7152、0.0722 加权；亮度小于等于阈值减膝区时提取为零，大于等于阈值加膝区时按亮度减阈值再除以亮度缩放原像素，膝区内部按二次曲线衰减。
3. 提取后立即构建整条链，每一级的宽高取上一级的宽高各自一半向上取整，直到某一维为 1 或者达到级数上限。
4. 级数上限为 8，配置超过上限时按 8 截断并在 Stats.Truncated 记录，Stats.Levels 返回实际级数。
5. 亮度落在软阈值膝区内部时提取值必须连续，二次衰减的端点与两侧公式相等，亮度略低于阈值减膝区时提取值接近零而不是原值。
6. Downsample 用 2 乘 2 面积平均从上一级重建目标级，级号必须在 1 到当前级数减一之间，否则返回 ErrLevelRange；重建之后上一级数据保持不变。
7. 最低分辨率级已经到 1 乘 1 时不再继续降采样，整条链在 1 乘 1 处停止。
8. Upsample 把指定级最近邻放大后按权重累加到上一级，权重非有限或者非正时不累加。
9. Composite 返回首级副本；脏污遮罩长度等于像素数时按逐像素一加遮罩相乘，长度不符时忽略；遮罩只作用于合成结果，不回写各级；合成之后不清空整条链，需要显式 Reset 才回到空状态。
10. Energy 返回各级像素均值的等权平均，用来核对逐级能量归一，面积加权后的总能量与源图提取结果偏差不超过万分之一。
11. 源图像含无穷大或无效数值像素时，提取阶段钳制到 65504，被钳制的像素数计入 Stats.Clamped，合成结果必须全部为有限值。

并发与容量约束：链状态由读写锁保护，Composite 与 Energy 可以并发读取，Extract、Downsample 与 Reset 独占；单帧级数上限 8，末级不小于 1 乘 1。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过用例，不得按固定输入写死结果；并发与高分辨率输入场景自行验证；实现只使用标准库并全部放在本模块内。

## 运行方式

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./...
```

测试文件位于 `tests/test_bloom_mip_chain_test.go`，包名同样为 `task`，通过 `impl "gsb/batch54-go-game-b-06"` 引用被测代码；只依赖标准库。
