package task

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

const (
	DefaultHonorCap int64 = 10000
	DefaultTierStep int64 = 1000
	DefaultMaxTier        = 5
)

var (
	ErrInvalidSeason   = errors.New("invalid season id")
	ErrInvalidPlayer   = errors.New("invalid player id")
	ErrInvalidRating   = errors.New("invalid rating")
	ErrInvalidHonor    = errors.New("invalid honor")
	ErrSeasonClosed    = errors.New("season already closed")
	ErrSeasonNotClosed = errors.New("season not closed")
	ErrUnknownAward    = errors.New("award not found")
	ErrReissueLimit    = errors.New("invalid reissue limit")
	ErrReissueTooEarly = errors.New("reissue window not reached")
)

// HonorConfig holds the conversion curve and reissue window.
type HonorConfig struct {
	HonorCap     int64
	TierStep     int64
	MaxTier      int
	ReissueAfter time.Duration
}

// HonorAward is the public record of one player award.
type HonorAward struct {
	AwardID  string
	SeasonID string
	PlayerID string
	Rating   int
	Honor    int64
	Points   int64
	Tier     int
	Issued   bool
	IssuedAt time.Time
}

// IssueResult reports the outcome of one Issue call.
type IssueResult struct {
	AwardID   string
	Tier      int
	Issued    bool
	Duplicate bool
}

// HonorState is the full snapshot of the converter.
type HonorState struct {
	Closed   map[string]bool
	ClosedAt map[string]time.Time
	Awards   []HonorAward
	ByPlayer map[string]string
	Seq      int
}

// HonorConverter converts season ratings and honor into tiered awards.
type HonorConverter struct {
	mu       sync.Mutex
	cfg      HonorConfig
	clock    func() time.Time
	closed   map[string]bool
	closedAt map[string]time.Time
	awards   map[string]*HonorAward
	byPlayer map[string]string
	seq      int
}

// NewHonorConverter builds a converter with the given curve.
func NewHonorConverter(cfg HonorConfig, clock func() time.Time) *HonorConverter {
	if cfg.HonorCap <= 0 {
		cfg.HonorCap = DefaultHonorCap
	}
	if cfg.TierStep <= 0 {
		cfg.TierStep = DefaultTierStep
	}
	if cfg.MaxTier <= 0 {
		cfg.MaxTier = DefaultMaxTier
	}
	if clock == nil {
		clock = time.Now
	}
	return &HonorConverter{
		cfg:      cfg,
		clock:    clock,
		closed:   make(map[string]bool),
		closedAt: make(map[string]time.Time),
		awards:   make(map[string]*HonorAward),
		byPlayer: make(map[string]string),
	}
}

// Close seals a season so late results can no longer change awards.
func (h *HonorConverter) Close(seasonID string, at time.Time) error {
	if seasonID == "" {
		return ErrInvalidSeason
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed[seasonID] {
		return ErrSeasonClosed
	}
	h.closed[seasonID] = true
	h.closedAt[seasonID] = at
	return nil
}

// Convert records a player rating and honor snapshot for a season.
func (h *HonorConverter) Convert(seasonID, playerID string, rating int, honor int64) (HonorAward, error) {
	if seasonID == "" {
		return HonorAward{}, ErrInvalidSeason
	}
	if playerID == "" {
		return HonorAward{}, ErrInvalidPlayer
	}
	if rating < 0 || rating > 5000 {
		return HonorAward{}, ErrInvalidRating
	}
	if honor < 0 {
		return HonorAward{}, ErrInvalidHonor
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed[seasonID] {
		return HonorAward{}, ErrSeasonClosed
	}

	cappedHonor := honor
	if cappedHonor > h.cfg.HonorCap {
		cappedHonor = h.cfg.HonorCap
	}
	points := int64(rating)*2 + cappedHonor/10
	key := playerAwardKey(seasonID, playerID)

	if awardID, ok := h.byPlayer[key]; ok {
		award := h.awards[awardID]
		if award == nil {
			return HonorAward{}, ErrUnknownAward
		}
		if points > award.Points {
			award.Points = points
		}
		if rating > award.Rating {
			award.Rating = rating
		}
		if honor > award.Honor {
			award.Honor = honor
		}
		if tier := h.tierOf(award.Points); tier > award.Tier {
			award.Tier = tier
		}
		return *award, nil
	}

	awardID := h.nextAwardID()
	award := &HonorAward{
		AwardID:  awardID,
		SeasonID: seasonID,
		PlayerID: playerID,
		Rating:   rating,
		Honor:    honor,
		Points:   points,
		Tier:     h.tierOf(points),
	}
	h.awards[awardID] = award
	h.byPlayer[key] = awardID
	return *award, nil
}

// TierOf maps award points to a tier.
func (h *HonorConverter) TierOf(points int64) int {
	return h.tierOf(points)
}

// Issue grants one award to the player backpack.
func (h *HonorConverter) Issue(awardID string) (IssueResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	award := h.awards[awardID]
	if award == nil {
		return IssueResult{}, ErrUnknownAward
	}
	if !h.closed[award.SeasonID] {
		return IssueResult{}, ErrSeasonNotClosed
	}
	if award.Issued {
		return IssueResult{
			AwardID:   award.AwardID,
			Tier:      award.Tier,
			Issued:    true,
			Duplicate: true,
		}, nil
	}

	award.Issued = true
	award.IssuedAt = h.clock()
	return IssueResult{
		AwardID: award.AwardID,
		Tier:    award.Tier,
		Issued:  true,
	}, nil
}

// Reissue grants unclaimed awards of a closed season up to limit.
func (h *HonorConverter) Reissue(seasonID string, limit int) ([]string, error) {
	if limit <= 0 {
		return nil, ErrReissueLimit
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.closed[seasonID] {
		return nil, ErrSeasonNotClosed
	}
	closedAt := h.closedAt[seasonID]
	now := h.clock()
	if now.Before(closedAt.Add(h.cfg.ReissueAfter)) {
		return nil, ErrReissueTooEarly
	}

	candidates := make([]string, 0)
	for awardID, award := range h.awards {
		if award.SeasonID == seasonID && !award.Issued {
			candidates = append(candidates, awardID)
		}
	}
	sort.Strings(candidates)
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}

	for _, awardID := range candidates {
		award := h.awards[awardID]
		award.Issued = true
		award.IssuedAt = now
	}
	return candidates, nil
}

// Sealed reports whether a season is closed.
func (h *HonorConverter) Sealed(seasonID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed[seasonID]
}

// Award returns one award by id.
func (h *HonorConverter) Award(awardID string) (HonorAward, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	award := h.awards[awardID]
	if award == nil {
		return HonorAward{}, ErrUnknownAward
	}
	return *award, nil
}

// AwardOf returns the award of one player in one season.
func (h *HonorConverter) AwardOf(seasonID, playerID string) (HonorAward, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	awardID, ok := h.byPlayer[playerAwardKey(seasonID, playerID)]
	if !ok {
		return HonorAward{}, ErrUnknownAward
	}
	award := h.awards[awardID]
	if award == nil {
		return HonorAward{}, ErrUnknownAward
	}
	return *award, nil
}

// Snapshot returns a deep copy of the converter state.
func (h *HonorConverter) Snapshot() HonorState {
	h.mu.Lock()
	defer h.mu.Unlock()

	state := HonorState{
		Closed:   make(map[string]bool, len(h.closed)),
		ClosedAt: make(map[string]time.Time, len(h.closedAt)),
		Awards:   make([]HonorAward, 0, len(h.awards)),
		ByPlayer: make(map[string]string, len(h.byPlayer)),
		Seq:      h.seq,
	}
	for seasonID, closed := range h.closed {
		state.Closed[seasonID] = closed
	}
	for seasonID, at := range h.closedAt {
		state.ClosedAt[seasonID] = at
	}
	for _, award := range h.awards {
		state.Awards = append(state.Awards, *award)
	}
	sort.Slice(state.Awards, func(i, j int) bool {
		return state.Awards[i].AwardID < state.Awards[j].AwardID
	})
	for key, awardID := range h.byPlayer {
		state.ByPlayer[key] = awardID
	}
	return state
}

// Restore replaces the converter state with a snapshot.
func (h *HonorConverter) Restore(state HonorState) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.closed = make(map[string]bool, len(state.Closed))
	h.closedAt = make(map[string]time.Time, len(state.ClosedAt))
	h.awards = make(map[string]*HonorAward, len(state.Awards))
	h.byPlayer = make(map[string]string, len(state.Awards))
	h.seq = state.Seq

	for seasonID, closed := range state.Closed {
		h.closed[seasonID] = closed
	}
	for seasonID, at := range state.ClosedAt {
		h.closedAt[seasonID] = at
	}
	for i := range state.Awards {
		award := state.Awards[i]
		copied := award
		h.awards[award.AwardID] = &copied
		h.byPlayer[playerAwardKey(award.SeasonID, award.PlayerID)] = award.AwardID
	}
	return nil
}

func (h *HonorConverter) tierOf(points int64) int {
	if points < 0 {
		return 1
	}
	tier := int(points/h.cfg.TierStep) + 1
	if tier < 1 {
		return 1
	}
	if tier > h.cfg.MaxTier {
		return h.cfg.MaxTier
	}
	return tier
}

func (h *HonorConverter) nextAwardID() string {
	for {
		h.seq++
		awardID := fmt.Sprintf("award-%d", h.seq)
		if _, exists := h.awards[awardID]; !exists {
			return awardID
		}
	}
}

func playerAwardKey(seasonID, playerID string) string {
	return seasonID + "\x00" + playerID
}
