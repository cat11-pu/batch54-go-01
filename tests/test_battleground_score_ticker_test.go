package task

import (
	"errors"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-20"
)

var tickBase = time.Unix(1700000000, 0).UTC()

func newTicker() *impl.ScoreTick {
	return impl.NewScoreTick(impl.TickerConfig{
		ScoreThreshold: 500,
		PointsPerNode:  10,
		TickInterval:   10 * time.Second,
		BonusTable:     []float64{1.0, 1.0, 1.2, 1.4},
	})
}

func capture(t *testing.T, s *impl.ScoreTick, nodeID, faction string, at time.Time) {
	t.Helper()
	if err := s.Capture(nodeID, faction, at); err != nil {
		t.Fatalf("capture %q: %v", nodeID, err)
	}
}

func settle(t *testing.T, s *impl.ScoreTick, now time.Time) []impl.ScoreDelta {
	t.Helper()
	deltas, err := s.Tick(now)
	if err != nil {
		t.Fatalf("tick: %v", err)
	}
	return deltas
}

func reachThreshold(t *testing.T, s *impl.ScoreTick) {
	t.Helper()
	capture(t, s, "n1", impl.FactionA, tickBase)
	capture(t, s, "n2", impl.FactionA, tickBase)
	for i := 0; i < 25; i++ {
		settle(t, s, tickBase.Add(time.Duration(i+1)*10*time.Second))
	}
}

func TestCaptureRejectsEmptyNode(t *testing.T) {
	s := newTicker()
	err := s.Capture("", impl.FactionA, tickBase)
	if !errors.Is(err, impl.ErrInvalidNode) {
		t.Fatalf("want ErrInvalidNode, got %v", err)
	}
}

func TestCaptureRejectsInvalidFaction(t *testing.T) {
	s := newTicker()
	err := s.Capture("n1", "C", tickBase)
	if !errors.Is(err, impl.ErrInvalidFaction) {
		t.Fatalf("want ErrInvalidFaction, got %v", err)
	}
}

func TestCaptureRejectsAfterFinish(t *testing.T) {
	s := newTicker()
	reachThreshold(t, s)
	res, ok := s.Finish(tickBase.Add(300 * time.Second))
	if !ok || res.Winner != impl.FactionA {
		t.Fatalf("want finished with winner A, got %+v ok=%v", res, ok)
	}
	err := s.Capture("n3", impl.FactionB, tickBase.Add(301*time.Second))
	if !errors.Is(err, impl.ErrMatchOver) {
		t.Fatalf("want ErrMatchOver, got %v", err)
	}
}

func TestCaptureSwitchesOwner(t *testing.T) {
	s := newTicker()
	capture(t, s, "n1", impl.FactionA, tickBase)
	capture(t, s, "n1", impl.FactionB, tickBase.Add(time.Second))
	if got, ok := s.Owner("n1"); !ok || got != impl.FactionB {
		t.Fatalf("want owner B, got %q ok=%v", got, ok)
	}
	if got := s.Nodes(impl.FactionA); len(got) != 0 {
		t.Fatalf("want no nodes for A, got %v", got)
	}
	if got := s.Nodes(impl.FactionB); !reflect.DeepEqual(got, []string{"n1"}) {
		t.Fatalf("want nodes [n1] for B, got %v", got)
	}
}

func TestOwnerReportsCapturedNodeOnly(t *testing.T) {
	s := newTicker()
	capture(t, s, "n1", impl.FactionA, tickBase)
	if got, ok := s.Owner("n1"); !ok || got != impl.FactionA {
		t.Fatalf("want owner A, got %q ok=%v", got, ok)
	}
	if got, ok := s.Owner("n9"); ok || got != "" {
		t.Fatalf("want unknown node, got %q ok=%v", got, ok)
	}
}

func TestTickScoresSingleNode(t *testing.T) {
	s := newTicker()
	capture(t, s, "n1", impl.FactionA, tickBase)
	now := tickBase.Add(10 * time.Second)
	deltas := settle(t, s, now)
	if len(deltas) != 1 {
		t.Fatalf("want 1 delta, got %d", len(deltas))
	}
	d := deltas[0]
	if d.Faction != impl.FactionA || d.Nodes != 1 || d.Raw != 10 || d.Multiplier != 1.0 || d.Delta != 10 {
		t.Fatalf("unexpected delta: %+v", d)
	}
	if !d.TickAt.Equal(now) {
		t.Fatalf("want tick at %v, got %v", now, d.TickAt)
	}
	if got := s.Score(impl.FactionA); got != 10 {
		t.Fatalf("want score 10, got %d", got)
	}
	if !s.LastTick().Equal(now) {
		t.Fatalf("want last tick %v, got %v", now, s.LastTick())
	}
}

func TestTickScoresTwoNodesWithBonus(t *testing.T) {
	s := newTicker()
	capture(t, s, "n1", impl.FactionA, tickBase)
	capture(t, s, "n2", impl.FactionA, tickBase)
	if got := s.Multiplier(impl.FactionA); got != 1.2 {
		t.Fatalf("want multiplier 1.2, got %v", got)
	}
	deltas := settle(t, s, tickBase.Add(10*time.Second))
	if len(deltas) != 1 {
		t.Fatalf("want 1 delta, got %d", len(deltas))
	}
	if deltas[0].Raw != 20 || deltas[0].Delta != 24 {
		t.Fatalf("want raw 20 delta 24, got %+v", deltas[0])
	}
	if got := s.Score(impl.FactionA); got != 24 {
		t.Fatalf("want score 24, got %d", got)
	}
}

func TestTickReturnsDeltasSortedByFaction(t *testing.T) {
	s := newTicker()
	capture(t, s, "n1", impl.FactionB, tickBase)
	capture(t, s, "n2", impl.FactionA, tickBase)
	deltas := settle(t, s, tickBase.Add(10*time.Second))
	if len(deltas) != 2 {
		t.Fatalf("want 2 deltas, got %d", len(deltas))
	}
	if deltas[0].Faction != impl.FactionA || deltas[1].Faction != impl.FactionB {
		t.Fatalf("want order [A B], got [%s %s]", deltas[0].Faction, deltas[1].Faction)
	}
	if deltas[0].Delta != 10 || deltas[1].Delta != 10 {
		t.Fatalf("want 10 each, got %+v", deltas)
	}
}

func TestMultiplierZeroNodesIsOne(t *testing.T) {
	s := newTicker()
	if got := s.Multiplier(impl.FactionB); got != 1.0 {
		t.Fatalf("want multiplier 1.0 with no nodes, got %v", got)
	}
}

func TestThresholdReportsConfig(t *testing.T) {
	s := newTicker()
	if got := s.Threshold(); got != 500 {
		t.Fatalf("want threshold 500, got %d", got)
	}
}

func TestFinishBeforeThresholdFalse(t *testing.T) {
	s := newTicker()
	capture(t, s, "n1", impl.FactionA, tickBase)
	capture(t, s, "n2", impl.FactionA, tickBase)
	settle(t, s, tickBase.Add(10*time.Second))
	if _, ok := s.Finish(tickBase.Add(20 * time.Second)); ok {
		t.Fatalf("match must not finish below threshold")
	}
	if got := s.Score(impl.FactionA); got != 24 {
		t.Fatalf("want score 24, got %d", got)
	}
}

func TestFinishAnnouncesWinnerAtThreshold(t *testing.T) {
	s := newTicker()
	reachThreshold(t, s)
	now := tickBase.Add(300 * time.Second)
	res, ok := s.Finish(now)
	if !ok {
		t.Fatalf("want finished=true at threshold")
	}
	if res.Winner != impl.FactionA || res.Reason != impl.ReasonScoreThreshold {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.ScoreA != 600 || res.ScoreB != 0 {
		t.Fatalf("want scores 600/0, got %d/%d", res.ScoreA, res.ScoreB)
	}
	if !res.FinishedAt.Equal(now) {
		t.Fatalf("want finished at %v, got %v", now, res.FinishedAt)
	}
}

func TestTickAfterFinishRejected(t *testing.T) {
	s := newTicker()
	reachThreshold(t, s)
	if _, ok := s.Finish(tickBase.Add(300 * time.Second)); !ok {
		t.Fatalf("want finished=true")
	}
	_, err := s.Tick(tickBase.Add(400 * time.Second))
	if !errors.Is(err, impl.ErrMatchOver) {
		t.Fatalf("want ErrMatchOver, got %v", err)
	}
}

func TestSnapshotRestorePreservesScore(t *testing.T) {
	s := newTicker()
	capture(t, s, "n1", impl.FactionA, tickBase)
	capture(t, s, "n2", impl.FactionA, tickBase)
	settle(t, s, tickBase.Add(10*time.Second))
	settle(t, s, tickBase.Add(20*time.Second))
	st, err := s.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	restored := impl.NewScoreTick(impl.TickerConfig{
		ScoreThreshold: 500,
		PointsPerNode:  10,
		TickInterval:   10 * time.Second,
		BonusTable:     []float64{1.0, 1.0, 1.2, 1.4},
	})
	if err := restored.Restore(st); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := restored.Score(impl.FactionA); got != 48 {
		t.Fatalf("want restored score 48, got %d", got)
	}
	if got, ok := restored.Owner("n2"); !ok || got != impl.FactionA {
		t.Fatalf("want owner A after restore, got %q ok=%v", got, ok)
	}
	if got := restored.Nodes(impl.FactionA); len(got) != 2 {
		t.Fatalf("want 2 nodes after restore, got %v", got)
	}
	if !restored.LastTick().Equal(tickBase.Add(20 * time.Second)) {
		t.Fatalf("want last tick preserved, got %v", restored.LastTick())
	}
}

func TestConcurrentCaptureDistinctNodesOwned(t *testing.T) {
	s := newTicker()
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = s.Capture("n"+strconv.Itoa(i), impl.FactionA, tickBase)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("capture %d: %v", i, err)
		}
	}
	got := s.Nodes(impl.FactionA)
	if len(got) != 8 {
		t.Fatalf("want 8 owned nodes, got %v", got)
	}
	for i := 0; i < 8; i++ {
		if got[i] != "n"+strconv.Itoa(i) {
			t.Fatalf("want sorted node list, got %v", got)
		}
	}
}
