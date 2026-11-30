package task

import (
	"errors"
	"math"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrRoomSpec        = errors.New("room spec invalid")
	ErrTapCount        = errors.New("tap count out of range")
	ErrSampleRate      = errors.New("sample rate out of range")
	ErrSendRange       = errors.New("send level out of range")
	ErrInvalidSourceID = errors.New("source id is empty")
	ErrDuplicateSource = errors.New("duplicate source")
	ErrUnknownSource   = errors.New("unknown source")
	ErrNotConfigured   = errors.New("topology not configured")
	ErrBlockMismatch   = errors.New("block length mismatch")
	ErrSnapshotVersion = errors.New("snapshot version mismatch")
)

const (
	// SpeedOfSound is the propagation speed used for tap delay mapping, in m/s.
	SpeedOfSound = 343.0
	// MaxTapDelayMS is the longest delay a single tap may carry.
	MaxTapDelayMS = 200.0
	// MaxTaps is the hard ceiling of the tap network.
	MaxTaps = 64
)

const (
	snapshotVersion = 1
	maxSampleRate   = 192000
	// One extra slot keeps a 200 ms delay representable even when separately
	// rounded predelay and tap-distance samples land one sample past the
	// continuous limit.
	delayLineCapacity = int(MaxTapDelayMS*float64(maxSampleRate)/1000.0) + 2
)

// RoomSpec describes the room geometry and the tap network request.
type RoomSpec struct {
	Width      float64
	Height     float64
	Depth      float64
	Taps       int
	PredelayMS float64
	Absorption float64
}

// TapSnapshot is the portable state of a ReflectionTap network.
type TapSnapshot struct {
	Version int
	Taps    int
	Sources int

	room            RoomSpec
	rate            int
	roomSet         bool
	rateSet         bool
	pendingRoom     bool
	pendingRate     bool
	pendingTapCount int

	activeRoom RoomSpec
	activeRate int
	activeTaps []tapSpec

	delay    []float32
	writePos int
	valid    int

	sources []sourceEntry
}

type sourceEntry struct {
	id   string
	send float64
}

type tapSpec struct {
	delay  int
	absPow float64
	gain   float32
}

// ReflectionTap renders an early reflection tap network on top of the dry
// signal, one block at a time.
type ReflectionTap struct {
	mu sync.Mutex

	// Requested configuration. It becomes active at the next Render boundary.
	room            RoomSpec
	rate            int
	roomSet         bool
	rateSet         bool
	pendingRoom     bool
	pendingRate     bool
	pendingTapCount int

	// Topology used by the block currently being rendered.
	activeRoom RoomSpec
	activeRate int
	activeTaps []tapSpec

	// Sources are settled into tap gains at each block boundary.
	sources     []sourceEntry
	sourceIndex map[string]int

	// The delay line is a ring of raw input samples. It is intentionally not
	// resized when the topology changes so in-flight tails survive.
	delay    []float32
	writePos int
	valid    int
}

// NewReflectionTap creates an unconfigured tap network.
func NewReflectionTap() *ReflectionTap {
	return &ReflectionTap{
		delay:       make([]float32, delayLineCapacity),
		sourceIndex: make(map[string]int),
	}
}

// SetRoom installs a room description; it takes effect at a block boundary.
func (t *ReflectionTap) SetRoom(spec RoomSpec) error {
	if !validDimension(spec.Width) || !validDimension(spec.Height) || !validDimension(spec.Depth) {
		return ErrRoomSpec
	}
	if !(spec.PredelayMS >= 0 && spec.PredelayMS <= MaxTapDelayMS) {
		return ErrRoomSpec
	}
	if !(spec.Absorption >= 0 && spec.Absorption <= 1) {
		return ErrRoomSpec
	}

	taps := spec.Taps
	if taps == 0 {
		taps = 8
	} else if taps < 1 || taps > MaxTaps {
		return ErrTapCount
	}
	if spec.Absorption == 0 {
		spec.Absorption = 0.5
	}
	spec.Taps = taps

	t.mu.Lock()
	defer t.mu.Unlock()

	t.room = spec
	t.roomSet = true
	t.pendingRoom = true
	t.pendingTapCount = spec.Taps
	return nil
}

// SetSampleRate installs the rendering sample rate.
func (t *ReflectionTap) SetSampleRate(rate int) error {
	if rate < 8000 || rate > maxSampleRate {
		return ErrSampleRate
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.rate = rate
	t.rateSet = true
	t.pendingRate = true
	return nil
}

// AddSource registers a source with its send level.
func (t *ReflectionTap) AddSource(id string, send float64) error {
	if id == "" {
		return ErrInvalidSourceID
	}
	if !(send >= 0 && send <= 1) {
		return ErrSendRange
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.sourceIndex == nil {
		t.sourceIndex = make(map[string]int)
	}
	if _, exists := t.sourceIndex[id]; exists {
		return ErrDuplicateSource
	}
	t.sourceIndex[id] = len(t.sources)
	t.sources = append(t.sources, sourceEntry{id: id, send: send})
	return nil
}

// RemoveSource drops a previously registered source.
func (t *ReflectionTap) RemoveSource(id string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	idx, exists := t.sourceIndex[id]
	if !exists {
		return ErrUnknownSource
	}
	delete(t.sourceIndex, id)
	t.sources = append(t.sources[:idx], t.sources[idx+1:]...)
	for i := idx; i < len(t.sources); i++ {
		t.sourceIndex[t.sources[i].id] = i
	}
	return nil
}

// Render produces one output block from one input block.
func (t *ReflectionTap) Render(in, out []float32) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.roomSet || !t.rateSet {
		return ErrNotConfigured
	}
	if len(in) == 0 || len(in) != len(out) {
		return ErrBlockMismatch
	}

	t.commitTopologyLocked()

	sendSum := 0.0
	for i := range t.sources {
		sendSum += t.sources[i].send
	}
	for i := range t.activeTaps {
		t.activeTaps[i].gain = float32(sendSum * t.activeTaps[i].absPow)
	}

	if len(t.delay) == 0 {
		t.delay = make([]float32, delayLineCapacity)
		t.writePos = 0
		t.valid = 0
	}

	buf := t.delay
	pos := t.writePos
	valid := t.valid
	capacity := len(buf)
	taps := t.activeTaps

	for i, x := range in {
		// Writing first makes a zero-delay tap read this exact sample while
		// all positive delays still read the preceding history.
		buf[pos] = x
		y := x
		for j := range taps {
			d := taps[j].delay
			if d == 0 {
				y += taps[j].gain * x
				continue
			}
			if d <= valid {
				idx := pos - d
				if idx < 0 {
					idx += capacity
				}
				y += taps[j].gain * buf[idx]
			}
		}
		out[i] = y

		pos++
		if pos == capacity {
			pos = 0
		}
		if valid < capacity {
			valid++
		}
	}

	t.writePos = pos
	t.valid = valid
	return nil
}

// TapCount reports how many taps are active in the current topology.
func (t *ReflectionTap) TapCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.pendingRoom {
		return t.pendingTapCount
	}
	return len(t.activeTaps)
}

// SourceCount reports how many sources are registered.
func (t *ReflectionTap) SourceCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.sources)
}

// Sources lists the registered source ids in registration order.
func (t *ReflectionTap) Sources() []string {
	t.mu.Lock()
	defer t.mu.Unlock()

	ids := make([]string, len(t.sources))
	for i := range t.sources {
		ids[i] = t.sources[i].id
	}
	return ids
}

// Reset clears delay lines and registered sources.
func (t *ReflectionTap) Reset() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.delay) == 0 {
		t.delay = make([]float32, delayLineCapacity)
	} else {
		clear(t.delay)
	}
	t.writePos = 0
	t.valid = 0

	t.sources = t.sources[:0]
	clear(t.sourceIndex)
	return nil
}

// Snapshot captures the network state.
func (t *ReflectionTap) Snapshot() TapSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()

	taps := len(t.activeTaps)
	if t.pendingRoom {
		taps = t.pendingTapCount
	}
	return TapSnapshot{
		Version:         snapshotVersion,
		Taps:            taps,
		Sources:         len(t.sources),
		room:            t.room,
		rate:            t.rate,
		roomSet:         t.roomSet,
		rateSet:         t.rateSet,
		pendingRoom:     t.pendingRoom,
		pendingRate:     t.pendingRate,
		pendingTapCount: t.pendingTapCount,
		activeRoom:      t.activeRoom,
		activeRate:      t.activeRate,
		activeTaps:      append([]tapSpec(nil), t.activeTaps...),
		delay:           append([]float32(nil), t.delay...),
		writePos:        t.writePos,
		valid:           t.valid,
		sources:         append([]sourceEntry(nil), t.sources...),
	}
}

// Restore reinstates a previously captured state.
func (t *ReflectionTap) Restore(s TapSnapshot) error {
	if s.Version != snapshotVersion {
		return ErrSnapshotVersion
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.room = s.room
	t.rate = s.rate
	t.roomSet = s.roomSet
	t.rateSet = s.rateSet
	t.pendingRoom = s.pendingRoom
	t.pendingRate = s.pendingRate
	t.pendingTapCount = s.pendingTapCount

	t.activeRoom = s.activeRoom
	t.activeRate = s.activeRate
	t.activeTaps = append([]tapSpec(nil), s.activeTaps...)

	t.delay = append([]float32(nil), s.delay...)
	t.writePos = s.writePos
	t.valid = s.valid

	t.sources = append([]sourceEntry(nil), s.sources...)
	t.sourceIndex = make(map[string]int, len(t.sources))
	for i := range t.sources {
		t.sourceIndex[t.sources[i].id] = i
	}
	return nil
}

func (t *ReflectionTap) commitTopologyLocked() {
	if !t.pendingRoom && !t.pendingRate {
		return
	}
	t.activeRoom = t.room
	t.activeRate = t.rate
	t.activeTaps = buildTaps(t.room, t.rate)
	t.pendingRoom = false
	t.pendingRate = false
}

func validDimension(v float64) bool {
	return v > 0 && v <= 100
}

func roomMinDimension(spec RoomSpec) float64 {
	dmin := spec.Width
	if spec.Height < dmin {
		dmin = spec.Height
	}
	if spec.Depth < dmin {
		dmin = spec.Depth
	}
	return dmin
}

func buildTaps(spec RoomSpec, rate int) []tapSpec {
	dmin := roomMinDimension(spec)
	predelaySamples := int(math.Round(spec.PredelayMS * float64(rate) / 1000))
	taps := make([]tapSpec, 0, spec.Taps)

	for k := 0; k < spec.Taps; k++ {
		totalMS := spec.PredelayMS + 2*float64(k)*dmin/SpeedOfSound*1000
		if totalMS > MaxTapDelayMS+1e-9 {
			break
		}
		extraSamples := int(math.Round(2 * float64(k) * dmin * float64(rate) / SpeedOfSound))
		delay := predelaySamples + extraSamples
		if delay >= delayLineCapacity {
			continue
		}
		taps = append(taps, tapSpec{
			delay:  delay,
			absPow: math.Pow(spec.Absorption, float64(k+1)),
		})
	}
	return taps
}
