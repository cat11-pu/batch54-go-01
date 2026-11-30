# batch54-go-safety-d-09

## 题面

<!-- PROMPT:BEGIN -->
一次提权漏洞排查里，巡检脚本把一批带 s 位的 shell 脚本标成了高危，逐个人工复核后发现没有一个能真正提权；反过来，一个确实带 u+s 的 ELF 程序，因为属主没有执行位，脚本也报了提权成功。两份清单都错，安全组据此做了错误的封禁和放行。继续追查还发现解释器链解析在遇到 /usr/bin/env 和互相指向的脚本时直接卡死，扫描结果又按目录遍历顺序输出，同一台机器两次扫描的清单顺序不同，审计无法比对。

现在把这块收敛到 gsb/batch54-go-safety-d-09 的 setuid_script_probe.go，包名 task，类型 ScriptProbe 扫描文件并用魔数与模式位判定真实提权效果。需要提供的公开接口如下，签名不得改动：

```go
func NewScriptProbe(resolve InterpResolver) *ScriptProbe
func (p *ScriptProbe) Inspect(path string, mode uint32, head []byte) (Finding, error)
func (p *ScriptProbe) ParseShebang(head []byte) (interp, arg string, err error)
func (p *ScriptProbe) ResolveInterp(path string, depth int) (InterpChain, error)
func (p *ScriptProbe) ActualElevation(f Finding) Elevation
func (p *ScriptProbe) Scan(root string) ([]Finding, error)
func (p *ScriptProbe) Explain(f Finding) string
func (p *ScriptProbe) Classify(f Finding) Kind
```

Finding 由 Path、Mode、Head、Kind、Script、Interp、Arg、Chain、Elevation 组成；Kind 区分 unknown、elf、script、data；Elevation 区分 none、setuid、setgid、setuid+setgid；InterpResolver 按路径返回文件开头若干字节。

故障与边界共 12 条，逐条落地：

① ParseShebang 要求开头恰好是 #!，否则返回 ErrNoShebang；跳过空白后解释器为空返回 ErrBadShebang；解释器到空白或换行为止，其余同一行内容去掉首尾空白作为参数。
② 文件类型按头部判定：前四字节是 0x7f 与 ELF 三个字母为 elf，以 #! 开头为 script，其余为 data；只看扩展名或只看模式位都不算数。
③ 模式里的文件类型不是普通文件时 Inspect 返回 ErrNotRegular，例如目录模式 0o040755，此时不再解析头部。
④ 脚本上的 u+s、g+s 由内核忽略，ActualElevation 必须返回 none，哪怕模式位里 s 与执行位同时存在。
⑤ ELF 的 u+s 只有在属主执行位同时存在时才有效，缺少 u+x 时返回 none；g+s 同理要求组执行位。
⑥ ELF 同时满足 u+s 与 g+s 时返回 setuid+setgid，只有一种时返回对应单项。
⑦ ResolveInterp 从给定路径出发逐层读取头部：仍是脚本就按 shebang 取出解释器继续，Entries 依次记录走过的路径，Final 是第一个非脚本路径。
⑧ 解释器链最多 4 层，超出返回 ErrInterpDepth；解释器是 /usr/bin/env 时取其后的第一个参数继续解析；链上出现重复路径返回 ErrInterpCycle，不得无限展开。
⑨ 读取解释器失败返回 ErrResolveFailed，错误里保留原始路径供审计比对。
⑩ Scan 只处理普通文件，读取每个文件前 512 字节交给 Inspect，结果按 Path 字典序升序返回，同一目录重复扫描顺序与内容一致。
⑪ Explain 按 kind/elevation 的固定格式输出，例如 elf/setuid；ActualElevation 不依赖 Finding 里预先填好的 Elevation 字段，必须按 Mode 与 Kind 重新推算。
⑫ Inspect 不得改写调用方传入的 head 切片，返回的 Finding.Head 只包含读到的前 512 字节；SUID 与 SGID 只反映模式位是否存在，与是否真正提权无关。

硬约束有两条：解释器链的深度上限固定为 4，超出必须报错而不是继续递归，链上出现环必须立即终止；Scan 的输出顺序与单次扫描结果必须稳定可重复，同一目录连续扫描两次得到完全相同的路径序列与判定。所有失败路径只返回上面列出的导出哨兵错误，调用方用 errors.Is 判定。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过测试、不得按固定输入写死；扫描与链解析自行验证；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go test ./...
```

- 模块路径：`gsb/batch54-go-safety-d-09`
- 包名：`task`
- 实现文件：`setuid_script_probe.go`
- 测试目录：`tests/test_setuid_script_probe_test.go`
