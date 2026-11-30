# batch54-go-safety-a-14

统一登录改造后，安全运营接连收到三张单子：同一名员工从两个客户端登录，拿到的本地角色一个多一个少；某项目的成员组在身份提供方里存在重复项，映射出来的属性列表越来越长，前端权限面板直接卡死；更严重的是清单里明明有一条拒绝规则针对管理员角色，实际登录后管理员权限照样生效。还有一次映射规则改版上线，已经登录的老会话权限被悄悄改成新规则的结果，运维无法解释。身份组要求把声明到本地身份的求值、多值折叠、冲突阻断和会话版本固定收进一个可测试的实现，按故障单里的声明样本重放。

实现位置是模块 gsb/batch54-go-safety-a-14 下的 oidc_claim_mapper.go，包名 task，核心类型 ClaimRule，求值器为 ClaimMapper。对外接口保持如下形式：

```
func NewClaimMapper(clock func() time.Time) *ClaimMapper
func (m *ClaimMapper) Apply(claims map[string]any) (Identity, error)
func (m *ClaimMapper) Stage(rules []ClaimRule) (int, error)
func (m *ClaimMapper) Activate(version int) error
func (m *ClaimMapper) MapForSession(sessionID string, claims map[string]any) (Identity, error)
func (m *ClaimMapper) Pin(sessionID string) int
func (m *ClaimMapper) Snapshot() (MapperState, error)
func (m *ClaimMapper) Restore(state MapperState) error
func (m *ClaimMapper) Version() int
func (m *ClaimMapper) Rules(version int) ([]ClaimRule, error)
```

需要落地的行为：

① 初始没有激活版本，Apply 与 MapForSession 在未激活时返回 ErrNoActiveMapping。

② Stage 校验规则：ClaimPath 非空，Op 只能是 eq、oneOf、contains、required，Effect 只能是 allow、deny，除 required 外 Target 必须非空，否则返回 ErrInvalidRule；成功后返回从 1 开始递增的版本号。

③ Activate 只接受已经 Stage 过的版本，未知版本返回 ErrVersionNotFound；激活后 Version 返回该版本号，Rules 返回该版本规则集的副本。

④ Apply 用当前激活版本求值，主体取 claims 里 sub 的字符串值；sub 缺失时主体为空字符串，不报错。

⑤ 标量 claim 按 eq 与 oneOf 和 Match 比较，命中 allow 规则时把 Value 写入 Target；Target 为 role 时进入 Roles，其余 Target 进入 Attrs 对应键；未命中的规则不产出任何值，也不报错。

⑥ contains 针对数组 claim，命中 Match 的元素本身作为输出值写入 Target；ClaimPath 支持点号访问嵌套对象，例如 realm_access.roles。

⑦ 同一 Target 的输出必须排序、去重，最多保留 16 个；groups 里重复出现的成员只能保留一份，超出上限的尾部丢弃。

⑧ 必需 claim 缺失或为空时返回 ErrRequiredClaimMissing，整次映射不落任何部分结果。

⑨ 同一属性同时被 allow 规则与 deny 规则命中视为冲突，整次映射返回 ErrClaimConflict，Identity 返回零值；deny 命中但没有 allow 产出时只是不输出该值。

⑩ Pin 把会话固定到当前激活版本，重复调用返回同一版本；MapForSession 对已固定会话按其固定版本求值，对新会话先固定到当前版本再求值。

⑪ Snapshot 保存激活版本、暂存版本、全部规则集与固定关系；Restore 先校验激活版本与所有固定版本都存在，失败返回 ErrVersionNotFound 且现状不变，成功则一次性替换。

⑫ 版本号只增不减，规则集按版本归档，不得原地覆盖已激活版本的内容。

硬性约束：会话固定版本必须稳定；单属性 16 个值的容量上限；快照恢复原子且失败不改现状；Pin 必须幂等。不要修改公开签名，不要按固定输入把结果写死，恢复路径自行验证。

验收方式为在任务包根目录执行 go test ./...，全部用例通过；只允许使用标准库的本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-14`，包名 `task`，实现文件 `oidc_claim_mapper.go`。

在任务包根目录执行：

```
go test ./...
```
