package task

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrUnknownRecipe   = errors.New("unknown recipe")
	ErrRecipeExists    = errors.New("recipe already exists")
	ErrInvalidRecipe   = errors.New("invalid recipe")
	ErrUnknownAffix    = errors.New("unknown affix")
	ErrAffixExists     = errors.New("affix already exists")
	ErrInvalidAffix    = errors.New("invalid affix")
	ErrUnknownItem     = errors.New("unknown item")
	ErrItemExists      = errors.New("item already registered")
	ErrSameItem        = errors.New("donor and host are the same item")
	ErrPlayerMismatch  = errors.New("player mismatch")
	ErrFamilyMismatch  = errors.New("affix family mismatch")
	ErrUnknownPlan     = errors.New("unknown plan")
	ErrPlanUsed        = errors.New("plan already committed")
	ErrPlanExpired     = errors.New("plan expired")
	ErrVersionConflict = errors.New("item version conflict")
	ErrMaterialShort   = errors.New("material short")
	ErrAffixLimit      = errors.New("affix limit exceeded")
)

// ForgeConfig 描述重铸台的运行参数。
type ForgeConfig struct {
	DefaultTTL        time.Duration
	MaxAffixesPerItem int
	Now               func() time.Time
}

// Affix 是一条具体词条。
type Affix struct {
	AffixID string
	Family  string
	Tier    int
	Value   int
}

// ItemRef 描述一件参与重铸的装备。
type ItemRef struct {
	ItemID   string
	PlayerID string
	Version  int
	Affixes  []Affix
}

// MaterialRef 描述一种重铸材料。
type MaterialRef struct {
	MaterialID string
	Tier       int
	Count      int
}

// RecipeSpec 描述一个重铸配方。
type RecipeSpec struct {
	RecipeID   string
	Family     string
	TierGate   int
	MaxAffixes int
	TTL        time.Duration
	Cost       []MaterialRef
}

// AffixSpec 描述词条登记信息。
type AffixSpec struct {
	AffixID string
	Family  string
	Tier    int
}

// ReforgeResult 描述一次成功重铸的结果。
type ReforgeResult struct {
	PlanID      string
	HostItemID  string
	Applied     []Affix
	Consumed    []MaterialRef
	HostVersion int
}

// ReforgeRecord 是重铸流水中的一条记录。
type ReforgeRecord struct {
	PlanID      string
	PlayerID    string
	HostItemID  string
	DonorItemID string
	Applied     []Affix
	At          time.Time
}

// ReforgePlan 维护重铸预览与提交，同时承载单次预览的内容。
type ReforgePlan struct {
	PlanID    string
	RecipeID  string
	PlayerID  string
	Host      ItemRef
	Donor     ItemRef
	Result    []Affix
	Cost      []MaterialRef
	ExpiresAt time.Time

	cfg   ForgeConfig
	state *forgeState
}

type itemEntry struct {
	item ItemRef
}

type planEntry struct {
	plan    ReforgePlan
	applied []Affix
	used    bool
}

type forgeState struct {
	mu      sync.Mutex
	affixes map[string]AffixSpec
	recipes map[string]RecipeSpec
	items   map[string]*itemEntry
	plans   map[string]*planEntry
	ledger  []ReforgeRecord
	seq     int
}

func NewReforgePlan(cfg ForgeConfig) *ReforgePlan {
	return &ReforgePlan{
		cfg: cfg,
		state: &forgeState{
			affixes: make(map[string]AffixSpec),
			recipes: make(map[string]RecipeSpec),
			items:   make(map[string]*itemEntry),
			plans:   make(map[string]*planEntry),
		},
	}
}

func (f *ReforgePlan) now() time.Time {
	if f.cfg.Now != nil {
		return f.cfg.Now()
	}
	return time.Now()
}

func cloneAffixes(in []Affix) []Affix {
	if len(in) == 0 {
		return nil
	}
	out := make([]Affix, len(in))
	copy(out, in)
	return out
}

func cloneMaterials(in []MaterialRef) []MaterialRef {
	if len(in) == 0 {
		return nil
	}
	out := make([]MaterialRef, len(in))
	copy(out, in)
	return out
}

func (f *ReforgePlan) RegisterAffix(spec AffixSpec) error {
	if spec.AffixID == "" || spec.Tier < 1 {
		return ErrInvalidAffix
	}
	f.state.mu.Lock()
	defer f.state.mu.Unlock()
	if _, ok := f.state.affixes[spec.AffixID]; ok {
		return ErrAffixExists
	}
	f.state.affixes[spec.AffixID] = spec
	return nil
}

func (f *ReforgePlan) RegisterRecipe(recipe RecipeSpec) error {
	if recipe.RecipeID == "" || len(recipe.Cost) == 0 {
		return ErrInvalidRecipe
	}
	if recipe.TTL <= 0 {
		recipe.TTL = f.cfg.DefaultTTL
	}
	f.state.mu.Lock()
	defer f.state.mu.Unlock()
	if _, ok := f.state.recipes[recipe.RecipeID]; ok {
		return ErrRecipeExists
	}
	recipe.Cost = cloneMaterials(recipe.Cost)
	f.state.recipes[recipe.RecipeID] = recipe
	return nil
}

func (f *ReforgePlan) RegisterItem(item ItemRef) error {
	f.state.mu.Lock()
	defer f.state.mu.Unlock()
	if _, ok := f.state.items[item.ItemID]; ok {
		return ErrItemExists
	}
	item.Affixes = cloneAffixes(item.Affixes)
	f.state.items[item.ItemID] = &itemEntry{item: item}
	return nil
}

func (f *ReforgePlan) BumpVersion(itemID string) error {
	f.state.mu.Lock()
	defer f.state.mu.Unlock()
	entry, ok := f.state.items[itemID]
	if !ok {
		return ErrUnknownItem
	}
	entry.item.Version++
	return nil
}

func (f *ReforgePlan) Preview(recipeID string, donor, host ItemRef) (ReforgePlan, error) {
	f.state.mu.Lock()
	defer f.state.mu.Unlock()

	recipe, ok := f.state.recipes[recipeID]
	if !ok {
		return ReforgePlan{}, ErrUnknownRecipe
	}
	if donor.ItemID == host.ItemID {
		return ReforgePlan{}, ErrSameItem
	}
	if donor.PlayerID != host.PlayerID {
		return ReforgePlan{}, ErrPlayerMismatch
	}

	for _, affix := range donor.Affixes {
		if _, ok := f.state.affixes[affix.AffixID]; !ok {
			return ReforgePlan{}, ErrUnknownAffix
		}
		if affix.Family != recipe.Family {
			return ReforgePlan{}, ErrFamilyMismatch
		}
	}

	// 版本与受体词条以登记表中的当前状态为准；供体只读取其词条。
	registeredHost, hostKnown := f.state.items[host.ItemID]
	if hostKnown {
		host = registeredHost.item
	}

	result := cloneAffixes(host.Affixes)
	introducedNewFamily := false
	for _, donorAffix := range donor.Affixes {
		familyPos := -1
		for i := range result {
			if result[i].Family == donorAffix.Family {
				familyPos = i
				break
			}
		}
		if familyPos >= 0 {
			// 同族互斥：以供体词条替换受体同族词条，不叠加、不扩列。
			result[familyPos] = donorAffix
			continue
		}
		result = append(result, donorAffix)
		introducedNewFamily = true
	}

	if introducedNewFamily && recipe.MaxAffixes > 0 && len(host.Affixes) >= recipe.MaxAffixes {
		return ReforgePlan{}, ErrAffixLimit
	}

	f.state.seq++
	plan := ReforgePlan{
		PlanID:    f.newPlanIDLocked(),
		RecipeID:  recipeID,
		PlayerID:  host.PlayerID,
		Host:      host,
		Donor:     donor,
		Result:    result,
		Cost:      cloneMaterials(recipe.Cost),
		ExpiresAt: f.now().Add(recipe.TTL),
		cfg:       f.cfg,
		state:     f.state,
	}
	f.state.plans[plan.PlanID] = &planEntry{
		plan:    plan,
		applied: cloneAffixes(donor.Affixes),
	}
	return plan, nil
}

func (f *ReforgePlan) newPlanIDLocked() string {
	return "plan-" + time.Now().UTC().Format("20060102T150405.000000000") + "-" + itoa(f.state.seq)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (f *ReforgePlan) Commit(planID string, mats []MaterialRef) (ReforgeResult, error) {
	f.state.mu.Lock()
	defer f.state.mu.Unlock()

	entry, ok := f.state.plans[planID]
	if !ok {
		return ReforgeResult{}, ErrUnknownPlan
	}
	if entry.used {
		return ReforgeResult{}, ErrPlanUsed
	}
	if now := f.now(); !now.Before(entry.plan.ExpiresAt) {
		return ReforgeResult{}, ErrPlanExpired
	}

	hostEntry, ok := f.state.items[entry.plan.Host.ItemID]
	if !ok {
		return ReforgeResult{}, ErrUnknownItem
	}
	if hostEntry.item.Version != entry.plan.Host.Version {
		return ReforgeResult{}, ErrVersionConflict
	}

	recipe, ok := f.state.recipes[entry.plan.RecipeID]
	if !ok {
		return ReforgeResult{}, ErrUnknownRecipe
	}

	provided := make(map[string]MaterialRef, len(mats))
	for _, mat := range mats {
		provided[mat.MaterialID] = mat
	}
	maxMaterialTier := 0
	for _, cost := range recipe.Cost {
		mat, ok := provided[cost.MaterialID]
		if !ok || mat.Count < cost.Count {
			return ReforgeResult{}, ErrMaterialShort
		}
		if mat.Tier < recipe.TierGate {
			return ReforgeResult{}, ErrMaterialShort
		}
		if mat.Tier > maxMaterialTier {
			maxMaterialTier = mat.Tier
		}
	}
	// 材料等级不足时不得生成高于材料等级的跃迁词条。
	for _, affix := range entry.applied {
		if affix.Tier > maxMaterialTier {
			return ReforgeResult{}, ErrMaterialShort
		}
	}

	if err := validatePlanLocked(f.cfg, entry.plan); err != nil {
		return ReforgeResult{}, err
	}

	consumed := cloneMaterials(recipe.Cost)
	hostEntry.item.Affixes = cloneAffixes(entry.plan.Result)
	hostEntry.item.Version++
	entry.used = true

	record := ReforgeRecord{
		PlanID:      entry.plan.PlanID,
		PlayerID:    entry.plan.PlayerID,
		HostItemID:  entry.plan.Host.ItemID,
		DonorItemID: entry.plan.Donor.ItemID,
		Applied:     cloneAffixes(entry.applied),
		At:          f.now(),
	}
	f.state.ledger = append(f.state.ledger, record)

	return ReforgeResult{
		PlanID:      entry.plan.PlanID,
		HostItemID:  entry.plan.Host.ItemID,
		Applied:     cloneAffixes(entry.applied),
		Consumed:    consumed,
		HostVersion: hostEntry.item.Version,
	}, nil
}

func (f *ReforgePlan) Cancel(planID string) error {
	f.state.mu.Lock()
	defer f.state.mu.Unlock()
	entry, ok := f.state.plans[planID]
	if !ok {
		return ErrUnknownPlan
	}
	if entry.used {
		return ErrPlanUsed
	}
	delete(f.state.plans, planID)
	return nil
}

func (f *ReforgePlan) Ledger(playerID string, limit int) ([]ReforgeRecord, error) {
	f.state.mu.Lock()
	defer f.state.mu.Unlock()

	records := make([]ReforgeRecord, 0, len(f.state.ledger))
	for i := len(f.state.ledger) - 1; i >= 0; i-- {
		if f.state.ledger[i].PlayerID == playerID {
			records = append(records, f.state.ledger[i])
		}
	}
	if limit > 0 && len(records) > limit {
		records = records[:limit]
	}
	return records, nil
}

func (f *ReforgePlan) TierOf(affixID string) int {
	f.state.mu.Lock()
	defer f.state.mu.Unlock()
	if spec, ok := f.state.affixes[affixID]; ok {
		return spec.Tier
	}
	return 0
}

func (f *ReforgePlan) Validate(plan ReforgePlan) error {
	return validatePlanLocked(f.cfg, plan)
}

func validatePlanLocked(cfg ForgeConfig, plan ReforgePlan) error {
	if cfg.MaxAffixesPerItem > 0 && len(plan.Result) > cfg.MaxAffixesPerItem {
		return ErrAffixLimit
	}
	return nil
}

func (f *ReforgePlan) Pending(planID string) (ReforgePlan, bool) {
	f.state.mu.Lock()
	defer f.state.mu.Unlock()
	entry, ok := f.state.plans[planID]
	if !ok || entry.used {
		return ReforgePlan{}, false
	}
	return entry.plan, true
}
