多路裁剪直播推流上线后，运维在监看墙上看到两类异常：某些输出画面右侧多出一条绿边，另一些输出在切换到竖屏裁切时整路黑屏几百毫秒；回放日志显示裁剪窗请求在普通帧上被直接采用，导致同一 GOP 内前后帧尺寸不一致。派生逻辑集中在 gsb/batch54-go-game-c-08 的 crop_output_deriver.go，类型名为 CropWindow，包为 task。

关键签名如下：

```go
func NewCropOutputDeriver(cfg DeriverConfig) *CropWindow
func (d *CropWindow) DefineOutput(id string, spec CropSpec) error
func (d *CropWindow) RemoveOutput(id string) error
func (d *CropWindow) AlignSpec(spec CropSpec) (CropSpec, error)
func (d *CropWindow) ApplyAtKeyframe(id string, spec CropSpec) error
func (d *CropWindow) Derive(frame Frame) ([]CropOut, error)
func (d *CropWindow) SetMaxOutputs(n int) error
func (d *CropWindow) Snapshot() DeriverSnapshot
func (d *CropWindow) Restore(s DeriverSnapshot) error
```

DeriverConfig 给定源宽高与输出路数上限，Frame 带帧号、是否关键帧、宽高与源代次。CropSpec 的坐标与宽高都以编码像素为单位，源尺寸取自配置而不是帧内字段。逐条行为如下：

① 裁剪窗坐标按偶数向上对齐，右、下边界不得超过编码尺寸；越界时先收窄宽高再判断，收窄后不足 2 返回 ErrSpecOutOfRange。例如源宽 1920、起点 1900、宽 100 时只能收窄到 20。
② 宽或高为奇数时按偶数向下收缩，收缩方向以不越出源边界为准，不得反向扩张把窗推出画面；归一后的宽高至少保留 2 像素。
③ 负坐标、宽高非正或起点已越过源尺寸返回 ErrSpecOutOfRange；AlignSpec 只做归一不落状态，不修改调用方传入的值。
④ DefineOutput 的 id 为空返回 ErrInvalidID，重复定义返回 ErrDuplicateOutput，路数达到上限返回 ErrCapacityExceeded，且已有输出的窗与在播结果不得改变。
⑤ RemoveOutput 对不存在的 id 返回 ErrUnknownOutput；移除后该路不再出现在派生结果里。
⑥ SetMaxOutputs 只接受正整数，否则返回 ErrInvalidCapacity；上限只影响新增定义，不裁剪既有输出。
⑦ ApplyAtKeyframe 提交的窗变更不得当帧生效：普通帧请求要挂起到下一个关键帧，同帧稍后出现 IDR 时由该 IDR 承接；只有 IDR 帧的 Derive 才能把挂起项原子换入，挂起项按提交顺序保留，同一关键帧到达时一次性全部换入。
⑧ 同一输出重复提交相同窗必须幂等，PendingChanges 保持 1，不得堆积多条待生效记录。
⑨ Derive 校验帧宽高与配置的源尺寸，不一致返回 ErrSourceMismatch；输出按 id 字典序返回，每路携带帧号、源代次与归一后的窗；没有任何输出时返回空切片而不是错误。
⑩ 同一源帧派生出的多路输出必须共享同一代次，源代次由输入帧透传，不得在派生阶段重新生成。
⑪ Snapshot 必须包含已定义输出、挂起变更表与上限；Restore 恢复后挂起变更仍能在下一个关键帧生效，上限与源尺寸以快照为准，非法快照返回 ErrSnapshotInvalid。

验收：在包目录执行 go test ./...，15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死；并发与恢复场景自行验证；只做本地实现，不引第三方依赖。

## 运行方式

模块路径 `gsb/batch54-go-game-c-08`，包名 `task`，入口文件 `crop_output_deriver.go`。

在包含 `go.mod` 的目录下执行：

```bash
go test ./...
```

共 15 条测试，应全部通过；也可先执行 `go build ./...` 与 `go vet ./...` 检查编译与静态问题。
