# 词条熔入与阶级重铸台（gsb/batch54-go-game-a-03）

## 题面

重铸台今天连出三张工单：「霜语护符」熔入一件火系供体后，面板上冒出两条同族火伤，数值还被叠成了二十五；另一单里玩家预览完先去强化了装备，回来照旧提交，材料扣了、词条却没换成新的；还有一单材料等级只有三，却合出了需要四级材料才能出的跃迁词条。值班铁匠按旧版对照了三遍，确认不是面板显示问题。数值策划要求把词条熔入、版本核对和材料等级这三条线重新理顺，别让装备面板和流水各说各话。

改动落在 `gsb/batch54-go-game-a-03` 的 `affix_refusion_forge.go`，包名 `task`，重铸台类型 `ReforgePlan`，构造函数 `NewReforgePlan(cfg ForgeConfig) *ReforgePlan`。涉及的关键方法：

- `(*ReforgePlan) RegisterAffix(spec AffixSpec) error`
- `(*ReforgePlan) RegisterRecipe(recipe RecipeSpec) error`
- `(*ReforgePlan) RegisterItem(item ItemRef) error`
- `(*ReforgePlan) BumpVersion(itemID string) error`
- `(*ReforgePlan) Preview(recipeID string, donor, host ItemRef) (ReforgePlan, error)`
- `(*ReforgePlan) Commit(planID string, mats []MaterialRef) (ReforgeResult, error)`
- `(*ReforgePlan) Cancel(planID string) error`
- `(*ReforgePlan) Ledger(playerID string, limit int) ([]ReforgeRecord, error)`
- `(*ReforgePlan) TierOf(affixID string) int`
- `(*ReforgePlan) Validate(plan ReforgePlan) error`
- `(*ReforgePlan) Pending(planID string) (ReforgePlan, bool)`

行为与边界：

① `RegisterAffix` 在词条 ID 为空或 Tier 小于 1 时返回 `ErrInvalidAffix`，重复登记返回 `ErrAffixExists`。
② `RegisterRecipe` 在配方 ID 或材料为空时返回 `ErrInvalidRecipe`，重复配方返回 `ErrRecipeExists`；配方 TTL 为 0 时使用 `ForgeConfig.DefaultTTL`。
③ `RegisterItem` 登记装备及其版本，重复登记返回 `ErrItemExists`；`BumpVersion` 让该装备版本加一，未知装备返回 `ErrUnknownItem`。
④ `Preview` 遇到未知配方返回 `ErrUnknownRecipe`；供体与受体是同一件装备返回 `ErrSameItem`；两件装备主人不同返回 `ErrPlayerMismatch`；版本只以受体装备为准，供体只读取词条。
⑤ `Preview` 要求供体词条已登记，否则返回 `ErrUnknownAffix`；供体词条族与配方族不一致返回 `ErrFamilyMismatch`；受体词条数已达配方上限且供体带入新族词条时返回 `ErrAffixLimit`。
⑥ `Preview` 生成唯一 PlanID，同一重铸台内不得重复，写入 `ExpiresAt` 为当前时间加配方 TTL，`Cost` 取配方材料，`Result` 为熔入后的词条集合；计划在提交前可以用 `Cancel` 撤销。
⑦ 同族互斥：受体已有火伤 +10、供体火伤 +15 时，结果只保留一条火伤 +15，词条总数不变，不能叠加出两条同族。
⑧ `Commit` 遇到未知计划返回 `ErrUnknownPlan`；已提交的计划再次提交返回 `ErrPlanUsed`；当前时间不早于 `ExpiresAt` 返回 `ErrPlanExpired`。
⑨ `Commit` 用登记表中装备的当前版本与计划记录的版本比对，不一致返回 `ErrVersionConflict`，装备词条与材料一件都不扣；预览写入的是登记表当时的版本。
⑩ 材料数量不足或材料等级低于配方 TierGate 返回 `ErrMaterialShort`，整单拒绝、零扣除；材料等级不足时不得生成高于材料等级的跃迁词条。
⑪ `Commit` 成功后按计划扣除材料、装备版本加一，并把本次 `Applied` 词条写入流水；流水记录带计划号、双方装备与时间戳，`Ledger` 按时间倒序返回该玩家记录，limit 小于等于 0 时返回全部。
⑫ `Validate` 校验结果词条数不超过 `MaxAffixesPerItem`，超出返回 `ErrAffixLimit`，`Commit` 必须在扣材料前先过这一关；校验失败时不改动任何装备版本。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死返回值；版本变化与重复提交自行验证；只用标准库做本地实现。

## 运行方式

```bash
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-a-03`；包名：`task`；实现文件：`affix_refusion_forge.go`；测试目录：`tests/`。
