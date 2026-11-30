package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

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

	cfg ForgeConfig
}

func NewReforgePlan(cfg ForgeConfig) *ReforgePlan {
	return &ReforgePlan{cfg: cfg}
}

func (f *ReforgePlan) RegisterAffix(spec AffixSpec) error {
	return errNotImplemented
}

func (f *ReforgePlan) RegisterRecipe(recipe RecipeSpec) error {
	return errNotImplemented
}

func (f *ReforgePlan) RegisterItem(item ItemRef) error {
	return errNotImplemented
}

func (f *ReforgePlan) BumpVersion(itemID string) error {
	return errNotImplemented
}

func (f *ReforgePlan) Preview(recipeID string, donor, host ItemRef) (ReforgePlan, error) {
	return ReforgePlan{}, errNotImplemented
}

func (f *ReforgePlan) Commit(planID string, mats []MaterialRef) (ReforgeResult, error) {
	return ReforgeResult{}, errNotImplemented
}

func (f *ReforgePlan) Cancel(planID string) error {
	return errNotImplemented
}

func (f *ReforgePlan) Ledger(playerID string, limit int) ([]ReforgeRecord, error) {
	return nil, errNotImplemented
}

func (f *ReforgePlan) TierOf(affixID string) int {
	return 0
}

func (f *ReforgePlan) Validate(plan ReforgePlan) error {
	return errNotImplemented
}

func (f *ReforgePlan) Pending(planID string) (ReforgePlan, bool) {
	return ReforgePlan{}, false
}
