package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrPetNotFound      = errors.New("pet not found")
	ErrPetExists        = errors.New("pet already exists")
	ErrInvalidOwner     = errors.New("invalid owner")
	ErrInvalidFood      = errors.New("invalid food")
	ErrInvalidMaterial  = errors.New("invalid material")
	ErrMaterialShort    = errors.New("material short")
	ErrStageInvalid     = errors.New("invalid target stage")
	ErrGrowthShort      = errors.New("growth short")
	ErrLevelShort       = errors.New("level short")
	ErrMoodShort        = errors.New("mood short")
	ErrInvalidSnapshot  = errors.New("invalid snapshot")
	ErrInvalidStageGate = errors.New("invalid stage gate")
)

// GrowthConfig 描述成长、衰减与离线补算参数。
type GrowthConfig struct {
	GrowthPerLevel      int
	OfflineCapHours     int
	MoodDecayPerHour    int
	SatietyDecayPerHour int
	SatietyFloor        int
	Now                 func() time.Time
}

// FoodSpec 描述一份食物带来的成长、心情与饱食增量。
type FoodSpec struct {
	ID      string
	Growth  int
	Mood    int
	Satiety int
}

// FeedResult 描述一次喂养后的可见状态。
type FeedResult struct {
	Growth  int
	Level   int
	Leveled bool
	Mood    int
	Satiety int
}

// StageGate 描述进化到某一阶段的门槛与材料。
type StageGate struct {
	Stage     int
	Level     int
	Growth    int
	Mood      int
	Materials map[string]int
}

// EvolveResult 描述一次进化结算。
type EvolveResult struct {
	Stage    int
	Consumed map[string]int
	Growth   int
}

// PetSnapshot 是宠物的完整可重放快照。
type PetSnapshot struct {
	PetID     string
	OwnerID   string
	Stage     int
	Level     int
	Growth    int
	Mood      int
	Satiety   int
	Materials map[string]int
	UpdatedAt time.Time
}

// PetView 是宠物的只读视图。
type PetView struct {
	PetID   string
	Stage   int
	Level   int
	Growth  int
	Mood    int
	Satiety int
}

// PetState 维护单只宠物的成长、心情、饱食与进化阶段。
type PetState struct {
	cfg   GrowthConfig
	gates map[int]StageGate
}

func NewPetState(cfg GrowthConfig) *PetState {
	return &PetState{cfg: cfg}
}

func (p *PetState) SetGate(gate StageGate) error {
	return errNotImplemented
}

func (p *PetState) Hatch(petID, ownerID string) error {
	return errNotImplemented
}

func (p *PetState) Bind(petID, ownerID string) error {
	return errNotImplemented
}

func (p *PetState) Feed(petID string, food FoodSpec) (FeedResult, error) {
	return FeedResult{}, errNotImplemented
}

func (p *PetState) Tick(petID string, now time.Time) error {
	return errNotImplemented
}

func (p *PetState) Evolve(petID string, targetStage int) (EvolveResult, error) {
	return EvolveResult{}, errNotImplemented
}

func (p *PetState) Mood(petID string) int {
	return 0
}

func (p *PetState) View(petID string) (PetView, error) {
	return PetView{}, errNotImplemented
}

func (p *PetState) Export(petID string) (PetSnapshot, error) {
	return PetSnapshot{}, errNotImplemented
}

func (p *PetState) Import(snap PetSnapshot) error {
	return errNotImplemented
}

func (p *PetState) GrantMaterial(petID, materialID string, n int) error {
	return errNotImplemented
}
