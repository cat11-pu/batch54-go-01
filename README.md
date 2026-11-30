# 题面

美术提交的一张 4096 镂空旗帜贴图在上线前被压成了实心红色，另一批法线贴图则在 alpha 通道里出现大面积噪点；质量组复测时发现，同一张图在质量模式下有的块保持高精度、有的块突然退回低精度，而日志里只记录了总块数，定位不到是哪一块降级。更严重的是，一张宽高都不是 4 的倍数的贴图在边缘出现越界读取，压缩器直接返回了半张图的数据，加载器按声明长度读取时把剩余块全部丢弃。质量组要求每一块的选型、误差和降级都能单独追溯。

问题落在 `gsb/batch54-go-game-b-14` 的 `texture_block_encoder.go`（包名 `task`，类型 `BlockFormat`）。请补齐并保持以下签名逐字一致：

- `NewEncoder(cfg EncoderConfig) *Encoder`
- `Choose(hint Format, channels ChannelMask) (BlockFormat, error)`
- `Blocks(w, h int) (bx, by int)`
- `EncodeBlock(blocks [16]Color, f BlockFormat) ([]byte, float64)`
- `ErrorBudget(minPSNR float64) error`
- `MipTailBytes(bpb int) int`
- `Validate(tex Texture) []string`
- `Stats() EncodeStats`
- `ResetStats()`
- `Supported() []BlockFormat`

行为与边界要求：
1. `Choose` 在 `FormatAuto` 下按通道掩码选型：纯 R 选 BC4，R 与 G 选 BC5，含 A 选 BC3，其余选 BC1。
2. 显式指定格式时校验通道匹配：BC1 不接受 alpha 通道，BC4 只接受单通道，BC5 只接受双通道，BC7 可承载任意组合，不匹配分别返回 `ErrAlphaUnsupported` 或 `ErrChannelMismatch`。
3. 通道掩码为 0 或含未知位返回 `ErrChannelMask`；未知格式返回 `ErrUnknownFormat`。
4. `BlockFormat` 的 `Name`、`HasAlpha`、`Bytes` 必须与选型结果一致：BC1 与 BC4 每块 8 字节，BC3、BC5、BC7 每块 16 字节，只有 BC3 与 BC7 带 alpha。
5. `Blocks` 按 4×4 向上取整；宽或高为 0 时返回 0。
6. 宽高不是 4 的倍数时，边缘块用最靠近的边界像素复制补齐，块数按向上取整计算，不得越界读取。
7. `EncodeBlock` 输入固定 16 个像素，输出长度必须等于格式的每块字节数；均匀块的重建峰值 PSNR 不得低于 30dB。
8. BC1 块内出现非 255 的 alpha 时，`Validate` 必须返回包含 alpha 不支持的问题项并建议改用 BC3，不能静默丢弃 alpha。
9. `ErrorBudget` 只接受大于 0 且不超过 100 的峰值 PSNR，越界返回 `ErrBudgetRange`；质量模式下某块达不到预算时只降级该块并累计 `Downgrades`，降级后的块使用 8 字节负载且仍可解码，其余块保持原格式。
10. `MipTailBytes` 对 8 与 16 字节块返回三级 mip 尾的字节数（分别为 24 与 48），其他块宽返回 -1。
11. `Validate` 检查尺寸、数据长度与格式支持情况，返回的问题文本需包含 `size` 等可检索关键词；`Stats` 累计编码块数、降级数与拒绝数。
12. `Supported` 返回 BC1、BC3、BC4、BC5、BC7 五种格式；编码可并行，但同一块的输出必须确定，计数用原子量累加。

硬约束：
- 并发与确定性：同一纹理块在任意并发顺序下编码结果一致，统计计数不得丢失。
- 资源与边界：每块字节数、块网格、mip 尾字节数都有固定上限，越界必须报错或返回 -1，不能截断。
- 幂等与降级范围：质量降级只影响当前块，重复校验同一纹理不得重复累计降级。

验收方式：在包根目录执行 `go test ./...`，15 条测试必须全部通过。不得修改或跳过测试，不得按固定输入写死结果；并发场景需自行验证。只做本地实现，仅使用 Go 标准库。

## 运行方式

模块路径 `gsb/batch54-go-game-b-14`，包名 `task`，被测文件 `texture_block_encoder.go`。在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
