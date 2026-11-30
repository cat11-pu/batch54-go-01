package task

import (
	"errors"
	"sync"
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

// SettleRecord 是一条可逐条复算的结算流水。
type SettleRecord struct {
	PetID   string
	Kind    string
	At      time.Time
	Details map[string]int
}

// pet 是单只宠物的内部账本。
type pet struct {
	ownerID     string
	stage       int
	level       int
	growth      int
	mood        int
	satiety     int
	materials   map[string]int
	lastSettled time.Time
	records     []SettleRecord
}

// PetState 维护宠物的成长、心情、饱食与进化阶段。
type PetState struct {
	cfg   GrowthConfig
	gates map[int]StageGate
	mu    sync.Mutex
	pets  map[string]*pet
}

func NewPetState(cfg GrowthConfig) *PetState {
	return &PetState{cfg: cfg, gates: map[int]StageGate{}, pets: map[string]*pet{}}
}

func (p *PetState) SetGate(gate StageGate) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if gate.Stage < 1 {
		return ErrInvalidStageGate
	}
	if _, ok := p.gates[gate.Stage]; ok {
		return ErrInvalidStageGate
	}
	materials := make(map[string]int, len(gate.Materials))
	for id, n := range gate.Materials {
		materials[id] = n
	}
	gate.Materials = materials
	p.gates[gate.Stage] = gate
	return nil
}

func (p *PetState) Hatch(petID, ownerID string) error {
	if ownerID == "" {
		return ErrInvalidOwner
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.pets[petID]; ok {
		return ErrPetExists
	}
	now := p.now()
	pt := &pet{
		ownerID:     ownerID,
		stage:       0,
		level:       1,
		growth:      0,
		mood:        80,
		satiety:     80,
		materials:   map[string]int{},
		lastSettled: now,
	}
	pt.records = append(pt.records, SettleRecord{
		PetID: petID, Kind: "hatch", At: now,
		Details: map[string]int{"level": 1, "mood": 80, "satiety": 80},
	})
	p.pets[petID] = pt
	return nil
}

func (p *PetState) Bind(petID, ownerID string) error {
	if ownerID == "" {
		return ErrInvalidOwner
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return ErrPetNotFound
	}
	pt.ownerID = ownerID
	return nil
}

func (p *PetState) Feed(petID string, food FoodSpec) (FeedResult, error) {
	if food.ID == "" || food.Growth < 0 || food.Mood < 0 || food.Satiety < 0 {
		return FeedResult{}, ErrInvalidFood
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return FeedResult{}, ErrPetNotFound
	}
	pt.growth += food.Growth
	pt.mood = clamp(pt.mood+food.Mood, 0, 100)
	pt.satiety = clamp(pt.satiety+food.Satiety, 0, 100)
	leveled := false
	if threshold := p.levelThreshold(pt.level); threshold > 0 && pt.growth >= threshold {
		pt.level++
		leveled = true
	}
	now := p.now()
	pt.records = append(pt.records, SettleRecord{
		PetID: petID, Kind: "feed", At: now,
		Details: map[string]int{
			"growth_added": food.Growth,
			"growth":       pt.growth,
			"level":        pt.level,
			"mood":         pt.mood,
			"satiety":      pt.satiety,
		},
	})
	return FeedResult{
		Growth:  pt.growth,
		Level:   pt.level,
		Leveled: leveled,
		Mood:    pt.mood,
		Satiety: pt.satiety,
	}, nil
}

func (p *PetState) Tick(petID string, now time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return ErrPetNotFound
	}
	if !now.After(pt.lastSettled) {
		return nil
	}
	elapsed := now.Sub(pt.lastSettled)
	hours := int(elapsed / time.Hour)
	if hours <= 0 {
		return nil
	}
	capped := false
	if cap := p.cfg.OfflineCapHours; cap > 0 && hours > cap {
		hours = cap
		capped = true
	}
	pt.mood = clamp(pt.mood-hours*p.cfg.MoodDecayPerHour, 0, 100)
	pt.satiety = clamp(pt.satiety-hours*p.cfg.SatietyDecayPerHour, p.cfg.SatietyFloor, 100)
	if capped {
		pt.lastSettled = now
	} else {
		pt.lastSettled = pt.lastSettled.Add(time.Duration(hours) * time.Hour)
	}
	pt.records = append(pt.records, SettleRecord{
		PetID: petID, Kind: "tick", At: now,
		Details: map[string]int{
			"hours":   hours,
			"mood":    pt.mood,
			"satiety": pt.satiety,
		},
	})
	return nil
}

func (p *PetState) Evolve(petID string, targetStage int) (EvolveResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return EvolveResult{}, ErrPetNotFound
	}
	if targetStage != pt.stage+1 {
		return EvolveResult{}, ErrStageInvalid
	}
	gate, ok := p.gates[targetStage]
	if !ok {
		return EvolveResult{}, ErrInvalidStageGate
	}
	if pt.level < gate.Level {
		return EvolveResult{}, ErrLevelShort
	}
	if pt.growth < gate.Growth {
		return EvolveResult{}, ErrGrowthShort
	}
	if pt.mood < gate.Mood {
		return EvolveResult{}, ErrMoodShort
	}
	for id, need := range gate.Materials {
		if need < 0 {
			return EvolveResult{}, ErrInvalidMaterial
		}
		if pt.materials[id] < need {
			return EvolveResult{}, ErrMaterialShort
		}
	}
	consumed := make(map[string]int, len(gate.Materials))
	for id, need := range gate.Materials {
		if need == 0 {
			continue
		}
		pt.materials[id] -= need
		if pt.materials[id] == 0 {
			delete(pt.materials, id)
		}
		consumed[id] = need
	}
	pt.stage = targetStage
	pt.records = append(pt.records, SettleRecord{
		PetID: petID, Kind: "evolve", At: p.now(),
		Details: map[string]int{"stage": pt.stage, "level": pt.level, "growth": pt.growth},
	})
	return EvolveResult{Stage: pt.stage, Consumed: consumed, Growth: pt.growth}, nil
}

func (p *PetState) Mood(petID string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return 0
	}
	return pt.mood
}

func (p *PetState) View(petID string) (PetView, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return PetView{}, ErrPetNotFound
	}
	return PetView{
		PetID:   petID,
		Stage:   pt.stage,
		Level:   pt.level,
		Growth:  pt.growth,
		Mood:    pt.mood,
		Satiety: pt.satiety,
	}, nil
}

func (p *PetState) Export(petID string) (PetSnapshot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return PetSnapshot{}, ErrPetNotFound
	}
	materials := make(map[string]int, len(pt.materials))
	for id, n := range pt.materials {
		materials[id] = n
	}
	return PetSnapshot{
		PetID:     petID,
		OwnerID:   pt.ownerID,
		Stage:     pt.stage,
		Level:     pt.level,
		Growth:    pt.growth,
		Mood:      pt.mood,
		Satiety:   pt.satiety,
		Materials: materials,
		UpdatedAt: pt.lastSettled,
	}, nil
}

func (p *PetState) Import(snap PetSnapshot) error {
	if snap.PetID == "" {
		return ErrInvalidSnapshot
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.pets[snap.PetID]; ok {
		return ErrPetExists
	}
	materials := make(map[string]int, len(snap.Materials))
	for id, n := range snap.Materials {
		materials[id] = n
	}
	p.pets[snap.PetID] = &pet{
		ownerID:     snap.OwnerID,
		stage:       snap.Stage,
		level:       snap.Level,
		growth:      snap.Growth,
		mood:        snap.Mood,
		satiety:     snap.Satiety,
		materials:   materials,
		lastSettled: snap.UpdatedAt,
	}
	return nil
}

func (p *PetState) GrantMaterial(petID, materialID string, n int) error {
	if materialID == "" || n <= 0 {
		return ErrInvalidMaterial
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return ErrPetNotFound
	}
	pt.materials[materialID] += n
	return nil
}

// Records 返回宠物结算流水的副本，供逐条复算。
func (p *PetState) Records(petID string) ([]SettleRecord, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pt, ok := p.pets[petID]
	if !ok {
		return nil, ErrPetNotFound
	}
	out := make([]SettleRecord, len(pt.records))
	for i, rec := range pt.records {
		details := make(map[string]int, len(rec.Details))
		for k, v := range rec.Details {
			details[k] = v
		}
		rec.Details = details
		out[i] = rec
	}
	return out, nil
}

func (p *PetState) levelThreshold(level int) int {
	if p.cfg.GrowthPerLevel <= 0 {
		return 0
	}
	return level * p.cfg.GrowthPerLevel
}

func (p *PetState) now() time.Time {
	if p.cfg.Now != nil {
		return p.cfg.Now()
	}
	return time.Now()
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
