package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-22"
)

func playbackCfg() impl.ReplayConfig {
	return impl.ReplayConfig{
		FrameDuration: 50 * time.Millisecond,
		AllowedRates:  []float64{1, 2, 4, 8},
		KeyframeKind:  "keyframe",
	}
}

func newPlayback() *impl.PlaybackRate {
	return impl.NewPlaybackRate(playbackCfg())
}

func frameEvent(ms int, kind, data string) impl.FrameEvent {
	return impl.FrameEvent{At: time.Duration(ms) * time.Millisecond, Kind: kind, Data: data}
}

func mustOpen(t *testing.T, p *impl.PlaybackRate, id string, duration time.Duration, events []impl.FrameEvent) {
	t.Helper()
	if err := p.Open(id, duration, events); err != nil {
		t.Fatalf("open %s: %v", id, err)
	}
}

func TestOpenRegistersReplay(t *testing.T) {
	p := newPlayback()
	events := []impl.FrameEvent{
		frameEvent(0, "keyframe", "k0"),
		frameEvent(30, "move", "m1"),
	}
	mustOpen(t, p, "r1", 500*time.Millisecond, events)
	if got := p.Cursor("r1"); got != 0 {
		t.Fatalf("cursor = %v, want 0", got)
	}
	if got := p.Rate("r1"); got != 1 {
		t.Fatalf("rate = %v, want 1", got)
	}
	st, err := p.State("r1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.ReplayID != "r1" || st.Duration != 500*time.Millisecond || st.Cursor != 0 || st.Rate != 1 || !st.Playing {
		t.Fatalf("state = %+v, want r1 500ms cursor 0 rate 1 playing", st)
	}
}

func TestOpenRejectsDuplicateReplay(t *testing.T) {
	p := newPlayback()
	mustOpen(t, p, "r1", time.Second, nil)
	if err := p.Open("r1", time.Second, nil); !errors.Is(err, impl.ErrReplayExists) {
		t.Fatalf("duplicate open: want ErrReplayExists, got %v", err)
	}
	if got := p.Cursor("r1"); got != 0 {
		t.Fatalf("cursor = %v, want 0 after a rejected reopen", got)
	}
}

func TestOpenRejectsBadDefinitions(t *testing.T) {
	p := newPlayback()
	if err := p.Open("", time.Second, nil); !errors.Is(err, impl.ErrBadReplay) {
		t.Fatalf("empty id: want ErrBadReplay, got %v", err)
	}
	if err := p.Open("r2", 0, nil); !errors.Is(err, impl.ErrBadReplay) {
		t.Fatalf("zero duration: want ErrBadReplay, got %v", err)
	}
	unsorted := []impl.FrameEvent{frameEvent(40, "move", "late"), frameEvent(10, "move", "early")}
	if err := p.Open("r3", 100*time.Millisecond, unsorted); !errors.Is(err, impl.ErrBadReplay) {
		t.Fatalf("unsorted events: want ErrBadReplay, got %v", err)
	}
}

func TestSeekSnapsToKeyframe(t *testing.T) {
	p := newPlayback()
	events := []impl.FrameEvent{
		frameEvent(0, "keyframe", "k0"),
		frameEvent(100, "move", "m1"),
		frameEvent(400, "keyframe", "k1"),
		frameEvent(450, "move", "m2"),
		frameEvent(550, "move", "m3"),
		frameEvent(800, "keyframe", "k2"),
	}
	mustOpen(t, p, "r1", time.Second, events)
	res, err := p.Seek("r1", 550*time.Millisecond)
	if err != nil {
		t.Fatalf("seek: %v", err)
	}
	if res.ReplayID != "r1" || res.Cursor != 550*time.Millisecond || res.Keyframe != 400*time.Millisecond {
		t.Fatalf("seek result = %+v, want cursor 550ms keyframe 400ms", res)
	}
	if got := p.Cursor("r1"); got != 550*time.Millisecond {
		t.Fatalf("cursor = %v, want 550ms", got)
	}
}

func TestSeekRejectsOutOfRange(t *testing.T) {
	p := newPlayback()
	mustOpen(t, p, "r1", time.Second, []impl.FrameEvent{frameEvent(0, "keyframe", "k0")})
	if _, err := p.Seek("r1", -time.Millisecond); !errors.Is(err, impl.ErrSeekRange) {
		t.Fatalf("negative seek: want ErrSeekRange, got %v", err)
	}
	if _, err := p.Seek("r1", time.Second+time.Millisecond); !errors.Is(err, impl.ErrSeekRange) {
		t.Fatalf("past end seek: want ErrSeekRange, got %v", err)
	}
	if got := p.Cursor("r1"); got != 0 {
		t.Fatalf("cursor = %v, want 0 after rejected seeks", got)
	}
}

func TestStepEmitsFrameEventsInOrder(t *testing.T) {
	p := newPlayback()
	events := []impl.FrameEvent{
		frameEvent(10, "move", "a"),
		frameEvent(20, "skill", "b"),
		frameEvent(30, "move", "c"),
	}
	mustOpen(t, p, "r1", 500*time.Millisecond, events)
	out, err := p.Step("r1", 50*time.Millisecond)
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("events = %d, want 3", len(out))
	}
	if out[0].At != 10*time.Millisecond || out[1].At != 20*time.Millisecond || out[2].At != 30*time.Millisecond {
		t.Fatalf("event times = %v, want 10ms 20ms 30ms", []time.Duration{out[0].At, out[1].At, out[2].At})
	}
	if out[0].Data != "a" || out[1].Kind != "skill" || out[2].Data != "c" {
		t.Fatalf("events = %+v, want the original payloads in time order", out)
	}
	if got := p.Cursor("r1"); got != 50*time.Millisecond {
		t.Fatalf("cursor = %v, want 50ms", got)
	}
}

func TestStepDoesNotRepeatEvents(t *testing.T) {
	p := newPlayback()
	events := []impl.FrameEvent{
		frameEvent(10, "move", "a"),
		frameEvent(20, "move", "b"),
		frameEvent(30, "move", "c"),
	}
	mustOpen(t, p, "r1", 500*time.Millisecond, events)
	if out, err := p.Step("r1", 50*time.Millisecond); err != nil || len(out) != 3 {
		t.Fatalf("first step: %d events err=%v, want 3", len(out), err)
	}
	out, err := p.Step("r1", 50*time.Millisecond)
	if err != nil {
		t.Fatalf("second step: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("second step returned %d events, want 0", len(out))
	}
	if got := p.Cursor("r1"); got != 100*time.Millisecond {
		t.Fatalf("cursor = %v, want 100ms", got)
	}
}

func TestStepStopsAtReplayEnd(t *testing.T) {
	p := newPlayback()
	events := []impl.FrameEvent{
		frameEvent(10, "move", "a"),
		frameEvent(20, "move", "b"),
		frameEvent(30, "move", "c"),
		frameEvent(40, "move", "d"),
		frameEvent(50, "move", "e"),
	}
	mustOpen(t, p, "r1", 100*time.Millisecond, events)
	out, err := p.Step("r1", 80*time.Millisecond)
	if err != nil || len(out) != 5 {
		t.Fatalf("step to end: %d events err=%v, want 5", len(out), err)
	}
	if got := p.Cursor("r1"); got != 80*time.Millisecond {
		t.Fatalf("cursor = %v, want 80ms", got)
	}
	out, err = p.Step("r1", 80*time.Millisecond)
	if err != nil {
		t.Fatalf("step past end: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("step past end returned %d events, want 0", len(out))
	}
	if got := p.Cursor("r1"); got != 100*time.Millisecond {
		t.Fatalf("cursor = %v, want the replay duration", got)
	}
	out, err = p.Step("r1", 50*time.Millisecond)
	if err != nil {
		t.Fatalf("step at end: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("step at end returned %d events, want 0", len(out))
	}
}

func TestPauseStopsCursorAndEvents(t *testing.T) {
	p := newPlayback()
	mustOpen(t, p, "r1", 500*time.Millisecond, []impl.FrameEvent{frameEvent(10, "move", "a")})
	if err := p.Pause("r1"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	out, err := p.Step("r1", 50*time.Millisecond)
	if err != nil {
		t.Fatalf("step while paused: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("step while paused returned %d events, want 0", len(out))
	}
	if got := p.Cursor("r1"); got != 0 {
		t.Fatalf("cursor = %v, want 0 while paused", got)
	}
	st, err := p.State("r1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Playing {
		t.Fatalf("state still reports playing after pause")
	}
}

func TestResumeContinuesFromCursor(t *testing.T) {
	p := newPlayback()
	events := []impl.FrameEvent{
		frameEvent(10, "move", "a"),
		frameEvent(20, "move", "b"),
	}
	mustOpen(t, p, "r1", 500*time.Millisecond, events)
	out, err := p.Step("r1", 15*time.Millisecond)
	if err != nil || len(out) != 1 || out[0].At != 10*time.Millisecond {
		t.Fatalf("first step: %+v err=%v, want the 10ms event", out, err)
	}
	if err := p.Pause("r1"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if out, _ := p.Step("r1", 50*time.Millisecond); len(out) != 0 {
		t.Fatalf("paused step returned %d events, want 0", len(out))
	}
	if err := p.Resume("r1", time.Unix(100, 0)); err != nil {
		t.Fatalf("resume: %v", err)
	}
	out, err = p.Step("r1", 20*time.Millisecond)
	if err != nil {
		t.Fatalf("step after resume: %v", err)
	}
	if len(out) != 1 || out[0].At != 20*time.Millisecond {
		t.Fatalf("events = %+v, want the 20ms event", out)
	}
	if got := p.Cursor("r1"); got != 35*time.Millisecond {
		t.Fatalf("cursor = %v, want 35ms", got)
	}
}

func TestStepRejectsNonPositiveDelta(t *testing.T) {
	p := newPlayback()
	mustOpen(t, p, "r1", 500*time.Millisecond, nil)
	if _, err := p.Step("r1", 0); !errors.Is(err, impl.ErrBadStep) {
		t.Fatalf("zero delta: want ErrBadStep, got %v", err)
	}
	if _, err := p.Step("r1", -time.Millisecond); !errors.Is(err, impl.ErrBadStep) {
		t.Fatalf("negative delta: want ErrBadStep, got %v", err)
	}
	if got := p.Cursor("r1"); got != 0 {
		t.Fatalf("cursor = %v, want 0 after rejected steps", got)
	}
}

func TestRateStartsAtOneAndAcceptsPresets(t *testing.T) {
	p := newPlayback()
	mustOpen(t, p, "r1", time.Second, []impl.FrameEvent{frameEvent(0, "keyframe", "k0")})
	if got := p.Rate("r1"); got != 1 {
		t.Fatalf("initial rate = %v, want 1", got)
	}
	if err := p.SetRate("r1", 2); err != nil {
		t.Fatalf("set rate 2: %v", err)
	}
	if got := p.Rate("r1"); got != 2 {
		t.Fatalf("rate = %v, want 2", got)
	}
	if err := p.SetRate("r1", 4); err != nil {
		t.Fatalf("set rate 4: %v", err)
	}
	st, err := p.State("r1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Rate != 4 {
		t.Fatalf("state rate = %v, want 4", st.Rate)
	}
}

func TestCloseReleasesReplay(t *testing.T) {
	p := newPlayback()
	mustOpen(t, p, "r1", time.Second, nil)
	if err := p.Close("r1"); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := p.Cursor("r1"); got != 0 {
		t.Fatalf("cursor = %v, want 0 for a closed replay", got)
	}
	if _, err := p.State("r1"); !errors.Is(err, impl.ErrUnknownReplay) {
		t.Fatalf("state after close: want ErrUnknownReplay, got %v", err)
	}
	mustOpen(t, p, "r1", 200*time.Millisecond, nil)
	if _, err := p.State("r1"); err != nil {
		t.Fatalf("reopened replay: %v", err)
	}
}

func TestUnknownReplayErrors(t *testing.T) {
	p := newPlayback()
	if _, err := p.State("missing"); !errors.Is(err, impl.ErrUnknownReplay) {
		t.Fatalf("state: want ErrUnknownReplay, got %v", err)
	}
	if _, err := p.Seek("missing", 0); !errors.Is(err, impl.ErrUnknownReplay) {
		t.Fatalf("seek: want ErrUnknownReplay, got %v", err)
	}
	if err := p.SetRate("missing", 2); !errors.Is(err, impl.ErrUnknownReplay) {
		t.Fatalf("set rate: want ErrUnknownReplay, got %v", err)
	}
	if _, err := p.Step("missing", time.Millisecond); !errors.Is(err, impl.ErrUnknownReplay) {
		t.Fatalf("step: want ErrUnknownReplay, got %v", err)
	}
	if err := p.Pause("missing"); !errors.Is(err, impl.ErrUnknownReplay) {
		t.Fatalf("pause: want ErrUnknownReplay, got %v", err)
	}
	if err := p.Resume("missing", time.Unix(0, 0)); !errors.Is(err, impl.ErrUnknownReplay) {
		t.Fatalf("resume: want ErrUnknownReplay, got %v", err)
	}
	if err := p.Close("missing"); !errors.Is(err, impl.ErrUnknownReplay) {
		t.Fatalf("close: want ErrUnknownReplay, got %v", err)
	}
	if got := p.Rate("missing"); got != 0 {
		t.Fatalf("rate = %v, want 0", got)
	}
	if got := p.Drift("missing"); got != 0 {
		t.Fatalf("drift = %v, want 0", got)
	}
}

func TestConcurrentStepEmitsEachEventOnce(t *testing.T) {
	p := newPlayback()
	events := []impl.FrameEvent{
		frameEvent(10, "move", "a"),
		frameEvent(20, "move", "b"),
		frameEvent(30, "move", "c"),
		frameEvent(40, "move", "d"),
		frameEvent(50, "move", "e"),
	}
	mustOpen(t, p, "r1", time.Second, events)

	const workers = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	var collected []impl.FrameEvent
	failures := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out, err := p.Step("r1", 50*time.Millisecond)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures++
				return
			}
			collected = append(collected, out...)
		}(i)
	}
	wg.Wait()
	if failures != 0 {
		t.Fatalf("failed steps = %d, want 0", failures)
	}
	if len(collected) != len(events) {
		t.Fatalf("emitted events = %d, want %d", len(collected), len(events))
	}
	seen := make(map[time.Duration]bool, len(events))
	for _, ev := range collected {
		if seen[ev.At] {
			t.Fatalf("event at %v was emitted twice", ev.At)
		}
		seen[ev.At] = true
	}
	for i, ev := range events {
		if !seen[ev.At] {
			t.Fatalf("event %d at %v was never emitted", i, ev.At)
		}
	}
	if got := p.Cursor("r1"); got != time.Second {
		t.Fatalf("cursor = %v, want 1000ms after %d steps", got, workers)
	}
}
