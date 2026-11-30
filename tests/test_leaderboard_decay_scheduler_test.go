package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-11"
)

var decayBase = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

func newDecayClock() *impl.DecayClock {
	return impl.NewDecayClock(impl.DecayConfig{DefaultPeriod: 24 * time.Hour, DefaultRate: 10})
}

func scheduleDaily(t *testing.T, c *impl.DecayClock, boardID string) {
	t.Helper()
	if err := c.Schedule(boardID, 24*time.Hour, 10); err != nil {
		t.Fatalf("schedule %s: %v", boardID, err)
	}
}

func seedPlayer(t *testing.T, c *impl.DecayClock, boardID, playerID string, score int) {
	t.Helper()
	if err := c.Track(boardID, playerID, decayBase); err != nil {
		t.Fatalf("track %s: %v", playerID, err)
	}
	if err := c.SetScore(boardID, playerID, score); err != nil {
		t.Fatalf("set score %s: %v", playerID, err)
	}
}

func TestScheduleRejectsNonPositivePeriod(t *testing.T) {
	c := newDecayClock()
	if err := c.Schedule("board-a", 0, 10); !errors.Is(err, impl.ErrInvalidPeriod) {
		t.Fatalf("zero period: want ErrInvalidPeriod, got %v", err)
	}
	if err := c.Schedule("board-b", -time.Hour, 10); !errors.Is(err, impl.ErrInvalidPeriod) {
		t.Fatalf("negative period: want ErrInvalidPeriod, got %v", err)
	}
}

func TestScheduleRejectsNonPositiveRate(t *testing.T) {
	c := newDecayClock()
	if err := c.Schedule("board-a", time.Hour, 0); !errors.Is(err, impl.ErrInvalidRate) {
		t.Fatalf("zero rate: want ErrInvalidRate, got %v", err)
	}
	if err := c.Schedule("board-b", time.Hour, -3); !errors.Is(err, impl.ErrInvalidRate) {
		t.Fatalf("negative rate: want ErrInvalidRate, got %v", err)
	}
}

func TestScheduleRejectsDuplicateBoard(t *testing.T) {
	c := newDecayClock()
	if err := c.Schedule("board-a", 24*time.Hour, 10); err != nil {
		t.Fatalf("first schedule: %v", err)
	}
	if err := c.Schedule("board-a", time.Hour, 5); !errors.Is(err, impl.ErrBoardExists) {
		t.Fatalf("duplicate schedule: want ErrBoardExists, got %v", err)
	}
}

func TestTrackRejectsUnknownBoard(t *testing.T) {
	c := newDecayClock()
	if err := c.Track("board-missing", "p1", decayBase); !errors.Is(err, impl.ErrNotScheduled) {
		t.Fatalf("want ErrNotScheduled, got %v", err)
	}
}

func TestTrackStoresZeroScore(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	if err := c.Track("board-a", "p1", decayBase); err != nil {
		t.Fatalf("track: %v", err)
	}
	score, err := c.Score("board-a", "p1")
	if err != nil {
		t.Fatalf("score: %v", err)
	}
	if score != 0 {
		t.Fatalf("want initial score 0, got %d", score)
	}
}

func TestConcurrentTrackKeepsAllPlayers(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")

	const total = 32
	var wg sync.WaitGroup
	errs := make(chan error, total)
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := c.Track("board-a", fmt.Sprintf("player-%02d", i), decayBase); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent track: %v", err)
	}
	for i := 0; i < total; i++ {
		if _, err := c.Score("board-a", fmt.Sprintf("player-%02d", i)); err != nil {
			t.Fatalf("player-%02d missing after concurrent track: %v", i, err)
		}
	}
	if got := len(c.Boards()); got != 1 {
		t.Fatalf("want 1 board, got %d", got)
	}
}

func TestSetScoreRejectsNegative(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	if err := c.Track("board-a", "p1", decayBase); err != nil {
		t.Fatalf("track: %v", err)
	}
	if err := c.SetScore("board-a", "p1", -1); !errors.Is(err, impl.ErrInvalidScore) {
		t.Fatalf("want ErrInvalidScore, got %v", err)
	}
}

func TestSetFloorRejectsNegative(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	if err := c.SetFloor("board-a", -5); !errors.Is(err, impl.ErrInvalidFloor) {
		t.Fatalf("want ErrInvalidFloor, got %v", err)
	}
}

func TestSweepRejectsUnknownBoard(t *testing.T) {
	c := newDecayClock()
	if _, err := c.Sweep("board-missing", decayBase); !errors.Is(err, impl.ErrNotScheduled) {
		t.Fatalf("want ErrNotScheduled, got %v", err)
	}
}

func TestSweepDeductsTwoPeriods(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	seedPlayer(t, c, "board-a", "p1", 100)

	events, err := c.Sweep("board-a", decayBase.Add(50*time.Hour))
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("want 1 event, got %d", len(events))
	}
	if events[0].Periods != 2 || events[0].Delta != 20 || events[0].ScoreAfter != 80 {
		t.Fatalf("unexpected event: %+v", events[0])
	}
	score, err := c.Score("board-a", "p1")
	if err != nil {
		t.Fatalf("score: %v", err)
	}
	if score != 80 {
		t.Fatalf("want score 80, got %d", score)
	}
}

func TestSweepEventsSortedByPlayerID(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	seedPlayer(t, c, "board-a", "p2", 100)
	seedPlayer(t, c, "board-a", "p1", 100)

	events, err := c.Sweep("board-a", decayBase.Add(74*time.Hour))
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("want 2 events, got %d", len(events))
	}
	if events[0].PlayerID != "p1" || events[1].PlayerID != "p2" {
		t.Fatalf("events not sorted by player id: %+v", events)
	}
	if events[0].Delta != 30 || events[1].Delta != 30 {
		t.Fatalf("want 30 per player, got %+v", events)
	}
}

func TestSweepAccumulatesAcrossCalls(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	seedPlayer(t, c, "board-a", "p1", 100)

	if _, err := c.Sweep("board-a", decayBase.Add(50*time.Hour)); err != nil {
		t.Fatalf("first sweep: %v", err)
	}
	second, err := c.Sweep("board-a", decayBase.Add(100*time.Hour))
	if err != nil {
		t.Fatalf("second sweep: %v", err)
	}
	if len(second) != 1 || second[0].Periods != 2 || second[0].Delta != 20 {
		t.Fatalf("unexpected second sweep events: %+v", second)
	}
	score, err := c.Score("board-a", "p1")
	if err != nil {
		t.Fatalf("score: %v", err)
	}
	if score != 60 {
		t.Fatalf("want score 60 after two sweeps, got %d", score)
	}
}

func TestHistoryReturnsNewestFirst(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	seedPlayer(t, c, "board-a", "p1", 100)

	if _, err := c.Sweep("board-a", decayBase.Add(50*time.Hour)); err != nil {
		t.Fatalf("first sweep: %v", err)
	}
	if _, err := c.Sweep("board-a", decayBase.Add(100*time.Hour)); err != nil {
		t.Fatalf("second sweep: %v", err)
	}
	history, err := c.History("board-a", "p1", 1)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("want 1 history entry, got %d", len(history))
	}
	if !history[0].At.Equal(decayBase.Add(100*time.Hour)) || history[0].Delta != 20 {
		t.Fatalf("history not newest first: %+v", history[0])
	}
}

func TestResumeReturnsCurrentScore(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	seedPlayer(t, c, "board-a", "p1", 100)

	if _, err := c.Sweep("board-a", decayBase.Add(50*time.Hour)); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	resumed, err := c.Resume("board-a", "p1", decayBase.Add(50*time.Hour))
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if resumed != 80 {
		t.Fatalf("want resumed score 80, got %d", resumed)
	}
	score, err := c.Score("board-a", "p1")
	if err != nil {
		t.Fatalf("score: %v", err)
	}
	if score != 80 {
		t.Fatalf("resume must not restore decayed score, got %d", score)
	}
}

func TestEventsSinceFiltersOldEvents(t *testing.T) {
	c := newDecayClock()
	scheduleDaily(t, c, "board-a")
	seedPlayer(t, c, "board-a", "p1", 100)

	if _, err := c.Sweep("board-a", decayBase.Add(50*time.Hour)); err != nil {
		t.Fatalf("first sweep: %v", err)
	}
	if _, err := c.Sweep("board-a", decayBase.Add(100*time.Hour)); err != nil {
		t.Fatalf("second sweep: %v", err)
	}
	events := c.EventsSince("board-a", decayBase.Add(100*time.Hour))
	if len(events) != 1 {
		t.Fatalf("want 1 event since cutoff, got %d", len(events))
	}
	if !events[0].At.Equal(decayBase.Add(100 * time.Hour)) {
		t.Fatalf("unexpected event time: %v", events[0].At)
	}
}
