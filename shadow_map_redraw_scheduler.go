package task

import (
	"errors"
	"sort"
	"sync"
)

const (
	// DefaultBudget is the default number of shadow maps redrawn per frame.
	DefaultBudget = 4
	// DefaultStaleFrames is the age at which a light is promoted.
	DefaultStaleFrames = 3
	// MaxBudget is the largest accepted per-frame redraw budget.
	MaxBudget = 32
)

var (
	ErrInvalidCaster = errors.New("invalid caster bounds")
	ErrInvalidLight  = errors.New("invalid light id")
	ErrInvalidBudget = errors.New("invalid redraw budget")
)

// LightID identifies one shadow casting light.
type LightID int

// Reason explains why a caster was requested.
type Reason int

const (
	// ReasonCasterMoved marks a caster transform change.
	ReasonCasterMoved Reason = iota
	// ReasonLightMoved marks a light transform change.
	ReasonLightMoved
	// ReasonExplicit marks a forced redraw request.
	ReasonExplicit
)

// AABB is a screen space caster bounds rectangle.
type AABB struct {
	MinX, MinY, MaxX, MaxY float64
}

// Rect is a screen space scissor rectangle.
type Rect struct {
	MinX, MinY, MaxX, MaxY float64
}

// Batch is one merged shadow map redraw batch.
type Batch struct {
	Light   LightID
	Casters []AABB
	Reason  Reason
}

// SchedulerConfig configures the redraw scheduler.
type SchedulerConfig struct {
	Viewport    Rect
	Budget      int
	StaleFrames int
}

type pendingRequest struct {
	light  LightID
	caster AABB
	reason Reason
}

type requestKey struct {
	light  LightID
	caster AABB
}

// ShadowRequest collects shadow map redraw requests for the current frame.
type ShadowRequest struct {
	mu sync.Mutex

	cfg SchedulerConfig

	requests     []pendingRequest
	requestIndex map[requestKey]int

	deferred map[LightID]Batch
	stale    map[LightID]uint64

	lastFrame    uint64
	hasCommitted bool
}

// NewShadowRequest builds a scheduler with defaults for unset fields.
func NewShadowRequest(cfg SchedulerConfig) *ShadowRequest {
	if cfg.Budget < 1 || cfg.Budget > MaxBudget {
		cfg.Budget = DefaultBudget
	}
	if cfg.StaleFrames <= 0 {
		cfg.StaleFrames = DefaultStaleFrames
	}
	return &ShadowRequest{
		cfg:          cfg,
		requestIndex: make(map[requestKey]int),
		deferred:     make(map[LightID]Batch),
		stale:        make(map[LightID]uint64),
	}
}

// Request registers one caster under one light for the current frame.
func (s *ShadowRequest) Request(light LightID, caster AABB, reason Reason) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if light < 0 {
		return ErrInvalidLight
	}
	if !(caster.MinX < caster.MaxX) || !(caster.MinY < caster.MaxY) {
		return ErrInvalidCaster
	}

	s.ensureLocked()
	key := requestKey{light: light, caster: caster}
	if index, ok := s.requestIndex[key]; ok {
		if reason > s.requests[index].reason {
			s.requests[index].reason = reason
		}
		return nil
	}

	s.requestIndex[key] = len(s.requests)
	s.requests = append(s.requests, pendingRequest{
		light:  light,
		caster: caster,
		reason: reason,
	})
	return nil
}

// Merge merges the pending requests into per-light batches.
func (s *ShadowRequest) Merge() []Batch {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ensureLocked()
	return s.mergeLocked()
}

// Scissor returns the viewport clipped union rectangle of b.
func (s *ShadowRequest) Scissor(b Batch) Rect {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.scissorLocked(b)
}

// Budget sets the maximum number of shadow maps redrawn per frame.
func (s *ShadowRequest) Budget(n int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if n < 1 || n > MaxBudget {
		return ErrInvalidBudget
	}
	s.ensureLocked()
	s.cfg.Budget = n
	return nil
}

// Next returns the batches scheduled for frame.
func (s *ShadowRequest) Next(frame uint64) []Batch {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ensureLocked()
	scheduled, _ := s.scheduleLocked()
	return scheduled
}

// Commit applies the schedule of frame and clears the request table.
func (s *ShadowRequest) Commit(frame uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ensureLocked()
	if s.hasCommitted && frame == s.lastFrame {
		return
	}

	candidates := s.candidateBatchesLocked()
	scheduled, deferred := s.selectLocked(candidates)
	selected := make(map[LightID]struct{}, len(scheduled))
	for _, batch := range scheduled {
		selected[batch.Light] = struct{}{}
		s.stale[batch.Light] = 0
	}
	for _, batch := range candidates {
		if _, ok := selected[batch.Light]; !ok {
			s.stale[batch.Light]++
		}
	}

	s.deferred = make(map[LightID]Batch, len(deferred))
	for _, batch := range deferred {
		s.deferred[batch.Light] = cloneBatch(batch)
	}
	s.requests = nil
	s.requestIndex = make(map[requestKey]int)
	s.lastFrame = frame
	s.hasCommitted = true
}

// StaleAge returns how many committed frames light has waited.
func (s *ShadowRequest) StaleAge(light LightID) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ensureLocked()
	return s.stale[light]
}

// Pending returns the number of distinct pending requests.
func (s *ShadowRequest) Pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ensureLocked()
	return len(s.requests)
}

// LastFrame returns the last committed frame number.
func (s *ShadowRequest) LastFrame() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.lastFrame
}

// Reset clears all requests, batches and staleness counters.
func (s *ShadowRequest) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ensureLocked()
	s.requests = nil
	s.requestIndex = make(map[requestKey]int)
	s.deferred = make(map[LightID]Batch)
	s.stale = make(map[LightID]uint64)
	s.lastFrame = 0
	s.hasCommitted = false
}

func (s *ShadowRequest) ensureLocked() {
	if s.cfg.Budget < 1 || s.cfg.Budget > MaxBudget {
		s.cfg.Budget = DefaultBudget
	}
	if s.cfg.StaleFrames <= 0 {
		s.cfg.StaleFrames = DefaultStaleFrames
	}
	if s.requestIndex == nil {
		s.requestIndex = make(map[requestKey]int)
	}
	if s.deferred == nil {
		s.deferred = make(map[LightID]Batch)
	}
	if s.stale == nil {
		s.stale = make(map[LightID]uint64)
	}
}

func (s *ShadowRequest) mergeLocked() []Batch {
	batches := make([]Batch, 0)
	byLight := make(map[LightID]int)
	for _, request := range s.requests {
		index, ok := byLight[request.light]
		if !ok {
			index = len(batches)
			byLight[request.light] = index
			batches = append(batches, Batch{Light: request.light, Reason: request.reason})
		}
		batches[index].Casters = append(batches[index].Casters, request.caster)
		if request.reason > batches[index].Reason {
			batches[index].Reason = request.reason
		}
	}
	sort.Slice(batches, func(i, j int) bool {
		return batches[i].Light < batches[j].Light
	})
	return batches
}

func (s *ShadowRequest) candidateBatchesLocked() []Batch {
	current := s.mergeLocked()
	currentByLight := make(map[LightID]Batch, len(current))
	lightSet := make(map[LightID]struct{}, len(current)+len(s.deferred))
	for _, batch := range current {
		currentByLight[batch.Light] = batch
		lightSet[batch.Light] = struct{}{}
	}
	for light := range s.deferred {
		lightSet[light] = struct{}{}
	}

	lights := make([]LightID, 0, len(lightSet))
	for light := range lightSet {
		lights = append(lights, light)
	}
	sort.Slice(lights, func(i, j int) bool {
		return lights[i] < lights[j]
	})

	candidates := make([]Batch, 0, len(lights))
	for _, light := range lights {
		oldBatch, hasOld := s.deferred[light]
		newBatch, hasNew := currentByLight[light]
		switch {
		case hasOld && hasNew:
			candidates = append(candidates, combineBatches(oldBatch, newBatch))
		case hasOld:
			candidates = append(candidates, cloneBatch(oldBatch))
		default:
			candidates = append(candidates, cloneBatch(newBatch))
		}
	}
	return candidates
}

func (s *ShadowRequest) scheduleLocked() ([]Batch, []Batch) {
	return s.selectLocked(s.candidateBatchesLocked())
}

func (s *ShadowRequest) selectLocked(candidates []Batch) ([]Batch, []Batch) {
	visible := make([]Batch, 0, len(candidates))
	for _, batch := range candidates {
		if _, ok := s.clipBatchLocked(batch); ok {
			visible = append(visible, batch)
		}
	}

	threshold := uint64(s.cfg.StaleFrames)
	sort.Slice(visible, func(i, j int) bool {
		left, right := visible[i], visible[j]
		leftAge, rightAge := s.stale[left.Light], s.stale[right.Light]
		leftStale := leftAge >= threshold
		rightStale := rightAge >= threshold
		if leftStale != rightStale {
			return leftStale
		}
		return left.Light < right.Light
	})

	limit := s.cfg.Budget
	if limit > len(visible) {
		limit = len(visible)
	}
	scheduled := make([]Batch, limit)
	copy(scheduled, visible[:limit])
	deferred := make([]Batch, len(visible)-limit)
	copy(deferred, visible[limit:])
	return scheduled, deferred
}

func (s *ShadowRequest) clipBatchLocked(batch Batch) (Rect, bool) {
	union, ok := unionCasters(batch.Casters)
	if !ok {
		return Rect{}, false
	}
	viewport := s.cfg.Viewport
	if !(viewport.MinX < viewport.MaxX) || !(viewport.MinY < viewport.MaxY) {
		return union, true
	}

	clipped := Rect{
		MinX: maxFloat(union.MinX, viewport.MinX),
		MinY: maxFloat(union.MinY, viewport.MinY),
		MaxX: minFloat(union.MaxX, viewport.MaxX),
		MaxY: minFloat(union.MaxY, viewport.MaxY),
	}
	if !(clipped.MinX < clipped.MaxX) || !(clipped.MinY < clipped.MaxY) {
		return Rect{}, false
	}
	return clipped, true
}

func (s *ShadowRequest) scissorLocked(batch Batch) Rect {
	clipped, ok := s.clipBatchLocked(batch)
	if !ok {
		return Rect{}
	}
	return clipped
}

func unionCasters(casters []AABB) (Rect, bool) {
	if len(casters) == 0 {
		return Rect{}, false
	}
	union := Rect{
		MinX: casters[0].MinX,
		MinY: casters[0].MinY,
		MaxX: casters[0].MaxX,
		MaxY: casters[0].MaxY,
	}
	for _, caster := range casters[1:] {
		union.MinX = minFloat(union.MinX, caster.MinX)
		union.MinY = minFloat(union.MinY, caster.MinY)
		union.MaxX = maxFloat(union.MaxX, caster.MaxX)
		union.MaxY = maxFloat(union.MaxY, caster.MaxY)
	}
	return union, true
}

func combineBatches(oldBatch, newBatch Batch) Batch {
	combined := Batch{
		Light:  oldBatch.Light,
		Reason: maxReason(oldBatch.Reason, newBatch.Reason),
	}
	combined.Casters = appendUniqueCasters(combined.Casters, oldBatch.Casters)
	combined.Casters = appendUniqueCasters(combined.Casters, newBatch.Casters)
	return combined
}

func appendUniqueCasters(dst, src []AABB) []AABB {
	seen := make(map[AABB]struct{}, len(dst)+len(src))
	for _, caster := range dst {
		seen[caster] = struct{}{}
	}
	for _, caster := range src {
		if _, ok := seen[caster]; ok {
			continue
		}
		seen[caster] = struct{}{}
		dst = append(dst, caster)
	}
	return dst
}

func cloneBatch(batch Batch) Batch {
	cloned := batch
	cloned.Casters = append([]AABB(nil), batch.Casters...)
	return cloned
}

func maxReason(left, right Reason) Reason {
	if left > right {
		return left
	}
	return right
}

func minFloat(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}

func maxFloat(left, right float64) float64 {
	if left > right {
		return left
	}
	return right
}
