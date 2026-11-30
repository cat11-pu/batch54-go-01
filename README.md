# 宠物成长、衰减与进化账本（gsb/batch54-go-game-a-02）

## 题面

客服工单里，玩家「雪团」的宠物离线三天再上线，心情直接归零、饱食触底，可按照规则只该结算上限内的小时数；同一账号两条喂养请求几乎同时到达时，成长值记了两份，等级却只跳了一级；还有一次进化材料扣光了，界面却提示失败，宠物仍停在原阶段。工单还附了两段录像：喂养请求在同一帧进入、成长条闪了两次，进化失败后材料背包却少了两格。运营要求把这只宠物的成长、衰减与进化账本重新做稳，并留出可逐条复算的结算记录，让离线补算、喂养并发和进化扣材料三件事都能对上账。

改动落在 `gsb/batch54-go-game-a-02` 的 `pet_growth_steward.go`，包名 `task`，状态类型 `PetState`，构造函数 `NewPetState(cfg GrowthConfig) *PetState`。涉及的关键方法：

- `(*PetState) SetGate(gate StageGate) error`
- `(*PetState) Hatch(petID, ownerID string) error`
- `(*PetState) Bind(petID, ownerID string) error`
- `(*PetState) Feed(petID string, food FoodSpec) (FeedResult, error)`
- `(*PetState) Tick(petID string, now time.Time) error`
- `(*PetState) Evolve(petID string, targetStage int) (EvolveResult, error)`
- `(*PetState) Mood(petID string) int`
- `(*PetState) View(petID string) (PetView, error)`
- `(*PetState) Export(petID string) (PetSnapshot, error)`
- `(*PetState) Import(snap PetSnapshot) error`
- `(*PetState) GrantMaterial(petID, materialID string, n int) error`

行为与边界：

① `Hatch` 建档时等级 1、阶段 0、成长 0、心情与饱食各 80；同一 ID 重复建档返回 `ErrPetExists`，空主人返回 `ErrInvalidOwner`。
② `Bind` 更换主人；空主人返回 `ErrInvalidOwner`，未知宠物返回 `ErrPetNotFound`。
③ `Feed` 在食物 ID 为空或任一增量为负时返回 `ErrInvalidFood`，未知宠物返回 `ErrPetNotFound`。
④ 喂养把成长值累加到宠物账上，成长只增不减；心情与饱食按食物属性叠加，并夹在 0 到 100 之间。
⑤ 成长值达到当前等级门槛时升级，一次喂养最多升一级，超出的成长值保留，不能丢也不能连跳；升级后门槛按新等级重新计算。
⑥ `Tick` 按上次结算到 now 的整小时数衰减心情与饱食，不足一小时的余量留到下次结算，饱食不低于配置下限、心情不低于 0；now 不晚于上次结算时间时不产生任何变化。
⑦ 离线补算的小时数受 `OfflineCapHours` 限制，离线再久也只结算上限小时，不能按真实时长无限衰减。
⑧ `Evolve` 只允许目标阶段等于当前阶段加一，否则返回 `ErrStageInvalid`；等级不足返回 `ErrLevelShort`，成长不足返回 `ErrGrowthShort`，心情不足返回 `ErrMoodShort`；同一阶段重复登记门槛返回 `ErrInvalidStageGate`。
⑨ 进化材料不足返回 `ErrMaterialShort`；材料扣除与阶段提升必须同时成功，失败不得留下已扣材料或半进化状态；成功后阶段加一，已消耗材料从背包移除，等级与成长值保持不变。
⑩ 同一宠物的 `Feed` 必须串行：两个并发喂养同时越过升级门槛时等级不能跳两级，也不能丢失任何成长值；`Export` 快照可重放。
⑪ `Import` 用快照重建宠物，已存在返回 `ErrPetExists`，PetID 为空返回 `ErrInvalidSnapshot`；快照要带上材料、心情、饱食与结算时间，导入后再次导出应与原快照逐字段一致。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死返回值；离线补算与并发喂养自行验证；只用标准库做本地实现。

## 运行方式

```bash
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-a-02`；包名：`task`；实现文件：`pet_growth_steward.go`；测试目录：`tests/`。
