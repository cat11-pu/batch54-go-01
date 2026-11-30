package task

import (
	"errors"
	"sync"
	"time"
)

// Faction identifiers used by the battleground.
const (
	FactionA = "A"
	FactionB = "B"
)

// Finish reasons reported by Finish.
const (
	ReasonScoreThreshold = "score_threshold"
	ReasonNodeCount      = "node_count"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidNode    = errors.New("invalid node id")
	ErrInvalidFaction = errors.New("invalid faction")
	ErrMatchOver      = errors.New("match already finished")
	ErrTimeWarp       = errors.New("tick timestamp precedes last tick")
)

// ScoreDelta is one faction settlement of a single tick.
type ScoreDelta struct {
	Faction    string
	TickAt     time.Time
	Nodes      int
	Raw        int64
	Multiplier float64
	Delta      int64
}

// Result is the final outcome of a battleground.
type Result struct {
	Winner     string
	ScoreA     int64
	ScoreB     int64
	NodesA     int
	NodesB     int
	FinishedAt time.Time
	Reason     string
}

// TickerConfig configures a ScoreTick.
type TickerConfig struct {
	ScoreThreshold int64
	PointsPerNode  int64
	TickInterval   time.Duration
	BonusTable     []float64
}

// TickerState is the exported state of a ScoreTick.
type TickerState struct {
	Owners     map[string]string
	CapturedAt map[string]time.Time
	ScoreA     int64
	ScoreB     int64
	LastTick   time.Time
	Finished   bool
	Result     Result
}

// ScoreTick scores a battleground by fixed ticks.
type ScoreTick struct {
	mu         sync.Mutex
	cfg        TickerConfig
	owners     map[string]string
	capturedAt map[string]time.Time
	scoreA     int64
	scoreB     int64
	lastTick   time.Time
	finished   bool
	result     Result
}

// NewScoreTick builds an empty battleground ticker.
func NewScoreTick(cfg TickerConfig) *ScoreTick {
	return &ScoreTick{cfg: cfg}
}

// Capture records that a faction took a control node.
func (s *ScoreTick) Capture(nodeID, faction string, at time.Time) error {
	return errNotImplemented
}

// Tick settles one tick interval and reports the score deltas.
func (s *ScoreTick) Tick(now time.Time) ([]ScoreDelta, error) { return nil, errNotImplemented }

// Multiplier reports the current control bonus of one faction.
func (s *ScoreTick) Multiplier(faction string) float64 { return 0 }

// Score reports the accumulated score of one faction.
func (s *ScoreTick) Score(faction string) int64 { return 0 }

// Threshold reports the score needed to win.
func (s *ScoreTick) Threshold() int64 { return 0 }

// Finish ends the match if the score threshold has been reached.
func (s *ScoreTick) Finish(now time.Time) (Result, bool) { return Result{}, false }

// Owner reports the faction holding one control node.
func (s *ScoreTick) Owner(nodeID string) (string, bool) { return "", false }

// Nodes lists the control nodes held by one faction.
func (s *ScoreTick) Nodes(faction string) []string { return nil }

// LastTick reports the timestamp of the last settled tick.
func (s *ScoreTick) LastTick() time.Time { return time.Time{} }

// Snapshot exports the whole ticker state.
func (s *ScoreTick) Snapshot() (TickerState, error) { return TickerState{}, errNotImplemented }

// Restore replaces the ticker state with a snapshot.
func (s *ScoreTick) Restore(st TickerState) error { return errNotImplemented }
