# batch54-go-safety-d-27

安全审计在月度复核里发现一条被长期忽略的越权风险：某台跳板机的 sudoers 里，同一名运维账号在文件前部被写成 NOPASSWD 放行，末尾又追加了一条要求口令的规则，实际请求却始终免密通过；另一台机器上的 /usr/bin/ls 规则本意只允许查看 /tmp 下的文件，值班人员却能直接读取 /etc/shadow；更严重的是两个命令别名互相引用，编辑工具保存后提权校验服务直接无响应，值班长只能手工回滚配置。三处现象都指向同一个组件：它按出现顺序保存规则、按用户、主机、命令三元组裁决请求，却没有把顺序、参数模式与别名展开的边界处理干净。

需要补全模块 `gsb/batch54-go-safety-d-27` 中 `sudoers_rule_matcher.go` 的实现，类型 `SudoRule`，包名 `task`。对外入口：

- `Parse(text string) (*Ruleset, error)`
- `(*Ruleset).Match(user, host, cmd string, args []string) (Verdict, error)`
- `(*Ruleset).Tags(v Verdict) TagSet`
- `(*Ruleset).Rules() []SudoRule`
- `(*Ruleset).Aliases() map[string][]string`
- `(*Ruleset).Alias(name string) ([]string, bool)`
- `(*Ruleset).Resolve(order []string) error`
- `(*Ruleset).Explain(v Verdict) string`

行为要求：

1. 文本按行解析，空行与 # 开头的注释忽略；每条用户规格按出现顺序编号，Index 从 0 开始递增。
2. 规则形如“用户规格 主机规格=(运行身份) 标签: 命令列表”；字段不足或缺少命令列表时返回 ErrSyntax。
3. 用户规格、主机规格支持逗号分隔的多值与 ALL；命令列表同样支持逗号分隔的多条命令。
4. User_Alias、Host_Alias、Cmnd_Alias 按声明顺序展开并参与匹配；引用未声明的别名返回 ErrUnknownAlias。
5. 匹配必须遍历全部规则，命中多条时以最后一条为准：前面的条目带 NOPASSWD、后面的条目不带，最终结果仍需口令。
6. 命令可带参数模式，如 /usr/bin/ls /tmp/* 只允许 /tmp 下的路径；写成 ALL 的条目放行任意参数。
7. NOPASSWD、PASSWD、SETENV、NOEXEC 等标签从命中条目继承；同一条目内重复出现的标签以靠后者为准。
8. 未命中任何规则时裁决为 deny，Index 为 -1；命中时 Index 为命中规则序号。
9. Tags 返回命中规则的标签集合，标签名统一大写；裁决为拒绝时返回空集合。
10. Rules 返回按声明顺序排列的规则副本；Aliases 返回别名的原始成员；Alias 返回展开后的成员。
11. Resolve 按给定顺序解析别名，别名相互引用形成环时返回 ErrAliasCycle，不得无限展开；递归展开深度上限 32 层。
12. Explain 输出可读说明，至少包含命中规则序号、命令与 allow 或 deny 的结论。

硬约束：

- 顺序与确定性：同一份文本重复解析必须得到完全相同的规则序列；匹配只认最后一条命中的规则，不因遍历方式或中间缓存改变结果。
- 并发只读：解析完成的规则集会被多个提权请求同时用于 Match、Tags 与 Explain，这些调用不得修改内部状态，别名展开结果在解析完成后保持稳定。

验收：`go test ./...` 的 15 条必须全部通过；不得修改、跳过测试，不得按固定输入写死结果；并发与重复解析行为请自行构造场景验证；只用标准库，只做本地实现。

## 运行方式

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-27`，包名 `task`，实现文件 `sudoers_rule_matcher.go`。
