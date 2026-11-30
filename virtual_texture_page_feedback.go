package task

import (
	"container/list"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"sync"
)

const (
	// DefaultSlots is the physical page slot count used when unset.
	DefaultSlots = 32
	// DefaultPageBytes is the page payload size used when unset.
	DefaultPageBytes = 4096
	// DefaultMaxMip is the highest mip level used when unset.
	DefaultMaxMip = 12
	// DefaultFeedbackWindow is the feedback merge window in frames.
	DefaultFeedbackWindow = 4
	// MaxMipBias is the absolute bound of the mip bias.
	MaxMipBias = 3.0
	// FeedbackRetentionWindows is how many windows of feedback are kept.
	FeedbackRetentionWindows = 2

	snapshotVersion = 1
)

var (
	ErrInvalidMip      = errors.New("invalid mip level")
	ErrPagePending     = errors.New("page request pending")
	ErrStaleTicket     = errors.New("stale page ticket")
	ErrInvalidPageData = errors.New("invalid page payload")
	ErrTooManyPending  = errors.New("too many pending page requests")
	ErrInvalidBias     = errors.New("mip bias out of range")
	ErrStaleFeedback   = errors.New("stale feedback frame")
	ErrBadSnapshot     = errors.New("malformed page table snapshot")
)

// PageID identifies one virtual texture page inside a mip level.
type PageID struct {
	X uint16
	Y uint16
}

// PageTicket is the handle returned by RequestPage.
type PageTicket struct {
	ID    uint64
	Page  PageID
	Mip   uint8
	Frame int
	Hit   bool
}

// VtConfig configures the virtual texture page table.
type VtConfig struct {
	Slots          int
	PageBytes      int
	MaxMip         uint8
	FeedbackWindow uint64
	MaxPending     int
	MipBias        float32
}

// VtStats is an aggregated counter snapshot of the page table.
type VtStats struct {
	Resident       int
	Slots          int
	Hits           uint64
	Misses         uint64
	Commits        uint64
	Evictions      uint64
	FeedbackEvents uint64
	Bias           float32
	Restores       uint64
	Seq            uint64
}

// VtPageTable tracks page residency, LRU eviction and mip feedback.
type VtPageTable struct {
	state *vtState
}

type vtKey struct {
	page PageID
	mip  uint8
}

type vtResident struct {
	key   vtKey
	frame int
	data  []byte
}

type vtPending struct {
	id    uint64
	key   vtKey
	frame int
}

type vtState struct {
	mu sync.Mutex

	slots          int
	pageBytes      int
	maxMip         uint8
	feedbackWindow uint64
	maxPending     int
	bias           float32

	seq      uint64
	maxFrame uint64

	hits           uint64
	misses         uint64
	commits        uint64
	evictions      uint64
	feedbackEvents uint64
	restores       uint64

	residents    map[vtKey]*vtResident
	pendingByKey map[vtKey]*vtPending
	pendingByID  map[uint64]*vtPending
	usedFrames   map[int]bool

	lru      *list.List
	lruElems map[vtKey]*list.Element

	feedback map[vtKey]map[uint64]int
}

func newVtState(cfg VtConfig) *vtState {
	slots := cfg.Slots
	if slots <= 0 {
		slots = DefaultSlots
	}
	pageBytes := cfg.PageBytes
	if pageBytes <= 0 {
		pageBytes = DefaultPageBytes
	}
	maxMip := cfg.MaxMip
	if maxMip == 0 {
		maxMip = DefaultMaxMip
	}
	feedbackWindow := cfg.FeedbackWindow
	if feedbackWindow == 0 {
		feedbackWindow = DefaultFeedbackWindow
	}
	maxPending := cfg.MaxPending
	if maxPending <= 0 {
		maxPending = slots
	}
	bias := cfg.MipBias
	if !validBias(bias) {
		bias = 0
	}

	return &vtState{
		slots:          slots,
		pageBytes:      pageBytes,
		maxMip:         maxMip,
		feedbackWindow: feedbackWindow,
		maxPending:     maxPending,
		bias:           bias,
		residents:      make(map[vtKey]*vtResident),
		pendingByKey:   make(map[vtKey]*vtPending),
		pendingByID:    make(map[uint64]*vtPending),
		usedFrames:     make(map[int]bool),
		lru:            list.New(),
		lruElems:       make(map[vtKey]*list.Element),
		feedback:       make(map[vtKey]map[uint64]int),
	}
}

func validBias(bias float32) bool {
	f := float64(bias)
	return !math.IsNaN(f) && !math.IsInf(f, 0) && math.Abs(f) <= MaxMipBias
}

// NewVtPageTable builds an empty page table.
func NewVtPageTable(cfg VtConfig) *VtPageTable {
	return &VtPageTable{state: newVtState(cfg)}
}

// Capacity reports the effective number of physical page slots.
func (v *VtPageTable) Capacity() int {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.slots
}

// PageBytes reports the effective page payload size.
func (v *VtPageTable) PageBytes() int {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pageBytes
}

// RequestPage resolves page at mip through the mip bias and reserves a slot.
func (v *VtPageTable) RequestPage(page PageID, mip uint8) (PageTicket, error) {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if mip > s.maxMip {
		return PageTicket{}, ErrInvalidMip
	}

	effective := int(mip) + int(math.Round(float64(s.bias)))
	if effective < 0 {
		effective = 0
	}
	if effective > int(s.maxMip) {
		effective = int(s.maxMip)
	}
	key := vtKey{page: page, mip: uint8(effective)}

	if _, ok := s.pendingByKey[key]; ok {
		return PageTicket{}, ErrPagePending
	}

	if resident, ok := s.residents[key]; ok {
		s.seq++
		s.hits++
		if elem := s.lruElems[key]; elem != nil {
			s.lru.MoveToBack(elem)
		}
		return PageTicket{
			ID:    s.seq,
			Page:  key.page,
			Mip:   key.mip,
			Frame: resident.frame,
			Hit:   true,
		}, nil
	}

	if len(s.pendingByID) >= s.maxPending {
		return PageTicket{}, ErrTooManyPending
	}

	frame, ok := s.freeFrameLocked()
	if !ok {
		victim := s.lru.Front()
		if victim == nil {
			return PageTicket{}, ErrTooManyPending
		}
		s.removeResidentLocked(victim.Value.(vtKey))
		frame, ok = s.freeFrameLocked()
		if !ok {
			return PageTicket{}, ErrTooManyPending
		}
	}

	s.seq++
	s.misses++
	pending := &vtPending{id: s.seq, key: key, frame: frame}
	s.pendingByKey[key] = pending
	s.pendingByID[pending.id] = pending
	s.usedFrames[frame] = true

	return PageTicket{
		ID:    pending.id,
		Page:  key.page,
		Mip:   key.mip,
		Frame: pending.frame,
		Hit:   false,
	}, nil
}

func (s *vtState) freeFrameLocked() (int, bool) {
	for frame := 0; frame < s.slots; frame++ {
		if !s.usedFrames[frame] {
			return frame, true
		}
	}
	return 0, false
}

// Commit fills the payload of a pending page request.
func (v *VtPageTable) Commit(ticket PageTicket, data []byte) error {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()

	pending := s.pendingByID[ticket.ID]
	if pending == nil ||
		ticket.Page != pending.key.page ||
		ticket.Mip != pending.key.mip ||
		ticket.Frame != pending.frame ||
		ticket.Hit {
		return ErrStaleTicket
	}
	if len(data) != s.pageBytes {
		return ErrInvalidPageData
	}

	payload := append([]byte(nil), data...)
	delete(s.pendingByKey, pending.key)
	delete(s.pendingByID, pending.id)
	s.residents[pending.key] = &vtResident{
		key:   pending.key,
		frame: pending.frame,
		data:  payload,
	}
	s.lruElems[pending.key] = s.lru.PushBack(pending.key)
	s.commits++
	return nil
}

// Evict removes up to n least recently used resident pages.
func (v *VtPageTable) Evict(n int) []PageID {
	if n <= 0 {
		return nil
	}

	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()

	withoutFeedback := make([]vtKey, 0, len(s.residents))
	withFeedback := make([]vtKey, 0, len(s.residents))
	for elem := s.lru.Front(); elem != nil; elem = elem.Next() {
		key := elem.Value.(vtKey)
		if len(s.feedback[key]) > 0 {
			withFeedback = append(withFeedback, key)
		} else {
			withoutFeedback = append(withoutFeedback, key)
		}
	}
	victims := append(withoutFeedback, withFeedback...)
	if n < len(victims) {
		victims = victims[:n]
	}

	evicted := make([]PageID, 0, len(victims))
	for _, key := range victims {
		evicted = append(evicted, key.page)
		s.removeResidentLocked(key)
	}
	return evicted
}

func (s *vtState) removeResidentLocked(key vtKey) bool {
	resident := s.residents[key]
	if resident == nil {
		return false
	}
	delete(s.residents, key)
	delete(s.usedFrames, resident.frame)
	if elem := s.lruElems[key]; elem != nil {
		s.lru.Remove(elem)
		delete(s.lruElems, key)
	}
	s.evictions++
	return true
}

// Feedback records one streaming feedback sample for page at mip.
func (v *VtPageTable) Feedback(page PageID, mip uint8, frame uint64) error {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if mip > s.maxMip {
		return ErrInvalidMip
	}
	if frame < s.maxFrame {
		return ErrStaleFeedback
	}

	s.maxFrame = frame
	window := frame / s.feedbackWindow
	s.pruneFeedbackLocked(window)

	key := vtKey{page: page, mip: mip}
	windows := s.feedback[key]
	if windows == nil {
		windows = make(map[uint64]int)
		s.feedback[key] = windows
	}
	if _, exists := windows[window]; exists {
		return nil
	}
	windows[window] = 1
	s.feedbackEvents++
	return nil
}

func (s *vtState) pruneFeedbackLocked(currentWindow uint64) {
	minimum := uint64(0)
	if currentWindow >= FeedbackRetentionWindows-1 {
		minimum = currentWindow - (FeedbackRetentionWindows - 1)
	}
	for key, windows := range s.feedback {
		for window := range windows {
			if window < minimum {
				delete(windows, window)
			}
		}
		if len(windows) == 0 {
			delete(s.feedback, key)
		}
	}
}

// FeedbackCount reports the retained feedback count of page at mip.
func (v *VtPageTable) FeedbackCount(page PageID, mip uint8) int {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.feedback[vtKey{page: page, mip: mip}])
}

// SetMipBias changes the mip bias applied to subsequent requests.
func (v *VtPageTable) SetMipBias(bias float32) error {
	if !validBias(bias) {
		return ErrInvalidBias
	}
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bias = bias
	return nil
}

// Bias reports the active mip bias.
func (v *VtPageTable) Bias() float32 {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bias
}

type snapshotResident struct {
	X     uint16 `json:"x"`
	Y     uint16 `json:"y"`
	Mip   uint8  `json:"mip"`
	Frame int    `json:"frame"`
	LRU   int    `json:"lru"`
}

type snapshotPending struct {
	ID    uint64 `json:"id"`
	X     uint16 `json:"x"`
	Y     uint16 `json:"y"`
	Mip   uint8  `json:"mip"`
	Frame int    `json:"frame"`
}

type snapshotFeedback struct {
	X      uint16 `json:"x"`
	Y      uint16 `json:"y"`
	Mip    uint8  `json:"mip"`
	Window uint64 `json:"window"`
	Count  int    `json:"count"`
}

type pageTableSnapshot struct {
	Version        int                `json:"version"`
	Slots          int                `json:"slots"`
	PageBytes      int                `json:"page_bytes"`
	MaxMip         uint8              `json:"max_mip"`
	FeedbackWindow uint64             `json:"feedback_window"`
	MaxPending     int                `json:"max_pending"`
	Bias           float32            `json:"bias"`
	Seq            uint64             `json:"seq"`
	MaxFrame       uint64             `json:"max_frame"`
	Hits           uint64             `json:"hits"`
	Misses         uint64             `json:"misses"`
	Commits        uint64             `json:"commits"`
	Evictions      uint64             `json:"evictions"`
	FeedbackEvents uint64             `json:"feedback_events"`
	Restores       uint64             `json:"restores"`
	Resident       []snapshotResident `json:"resident"`
	Pending        []snapshotPending  `json:"pending"`
	Feedback       []snapshotFeedback `json:"feedback"`
}

// Snapshot serializes the whole page table.
func (v *VtPageTable) Snapshot() ([]byte, error) {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()

	snapshot := pageTableSnapshot{
		Version:        snapshotVersion,
		Slots:          s.slots,
		PageBytes:      s.pageBytes,
		MaxMip:         s.maxMip,
		FeedbackWindow: s.feedbackWindow,
		MaxPending:     s.maxPending,
		Bias:           s.bias,
		Seq:            s.seq,
		MaxFrame:       s.maxFrame,
		Hits:           s.hits,
		Misses:         s.misses,
		Commits:        s.commits,
		Evictions:      s.evictions,
		FeedbackEvents: s.feedbackEvents,
		Restores:       s.restores,
		Resident:       make([]snapshotResident, 0, len(s.residents)),
		Pending:        make([]snapshotPending, 0, len(s.pendingByID)),
		Feedback:       make([]snapshotFeedback, 0),
	}

	lruRank := make(map[vtKey]int, len(s.residents))
	rank := 0
	for elem := s.lru.Front(); elem != nil; elem = elem.Next() {
		lruRank[elem.Value.(vtKey)] = rank
		rank++
	}
	for key, resident := range s.residents {
		snapshot.Resident = append(snapshot.Resident, snapshotResident{
			X:     key.page.X,
			Y:     key.page.Y,
			Mip:   key.mip,
			Frame: resident.frame,
			LRU:   lruRank[key],
		})
	}
	sort.Slice(snapshot.Resident, func(i, j int) bool {
		return lessKey(
			vtKey{page: PageID{X: snapshot.Resident[i].X, Y: snapshot.Resident[i].Y}, mip: snapshot.Resident[i].Mip},
			vtKey{page: PageID{X: snapshot.Resident[j].X, Y: snapshot.Resident[j].Y}, mip: snapshot.Resident[j].Mip},
		)
	})

	for _, pending := range s.pendingByID {
		snapshot.Pending = append(snapshot.Pending, snapshotPending{
			ID:    pending.id,
			X:     pending.key.page.X,
			Y:     pending.key.page.Y,
			Mip:   pending.key.mip,
			Frame: pending.frame,
		})
	}
	sort.Slice(snapshot.Pending, func(i, j int) bool {
		return lessKey(
			vtKey{page: PageID{X: snapshot.Pending[i].X, Y: snapshot.Pending[i].Y}, mip: snapshot.Pending[i].Mip},
			vtKey{page: PageID{X: snapshot.Pending[j].X, Y: snapshot.Pending[j].Y}, mip: snapshot.Pending[j].Mip},
		)
	})

	for key, windows := range s.feedback {
		for window, count := range windows {
			snapshot.Feedback = append(snapshot.Feedback, snapshotFeedback{
				X:      key.page.X,
				Y:      key.page.Y,
				Mip:    key.mip,
				Window: window,
				Count:  count,
			})
		}
	}
	sort.Slice(snapshot.Feedback, func(i, j int) bool {
		left := vtKey{page: PageID{X: snapshot.Feedback[i].X, Y: snapshot.Feedback[i].Y}, mip: snapshot.Feedback[i].Mip}
		right := vtKey{page: PageID{X: snapshot.Feedback[j].X, Y: snapshot.Feedback[j].Y}, mip: snapshot.Feedback[j].Mip}
		if left != right {
			return lessKey(left, right)
		}
		return snapshot.Feedback[i].Window < snapshot.Feedback[j].Window
	})

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return nil, err
	}
	return data, nil
}

func lessKey(a, b vtKey) bool {
	if a.page.X != b.page.X {
		return a.page.X < b.page.X
	}
	if a.page.Y != b.page.Y {
		return a.page.Y < b.page.Y
	}
	return a.mip < b.mip
}

// Restore replaces the table state with a snapshot produced by Snapshot.
func (v *VtPageTable) Restore(data []byte) error {
	next, err := decodeSnapshot(data)
	if err != nil {
		return ErrBadSnapshot
	}

	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()

	s.slots = next.slots
	s.pageBytes = next.pageBytes
	s.maxMip = next.maxMip
	s.feedbackWindow = next.feedbackWindow
	s.maxPending = next.maxPending
	s.bias = next.bias
	s.seq = next.seq
	s.maxFrame = next.maxFrame
	s.hits = next.hits
	s.misses = next.misses
	s.commits = next.commits
	s.evictions = next.evictions
	s.feedbackEvents = next.feedbackEvents
	s.restores = next.restores + 1
	s.residents = next.residents
	s.pendingByKey = next.pendingByKey
	s.pendingByID = next.pendingByID
	s.usedFrames = next.usedFrames
	s.lru = next.lru
	s.lruElems = next.lruElems
	s.feedback = next.feedback
	return nil
}

func decodeSnapshot(data []byte) (*vtState, error) {
	var snapshot pageTableSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	if snapshot.Version != snapshotVersion {
		return nil, ErrBadSnapshot
	}
	if snapshot.Slots <= 0 || snapshot.PageBytes <= 0 || snapshot.MaxMip == 0 ||
		snapshot.FeedbackWindow == 0 || snapshot.MaxPending <= 0 ||
		!validBias(snapshot.Bias) {
		return nil, ErrBadSnapshot
	}

	state := &vtState{
		slots:          snapshot.Slots,
		pageBytes:      snapshot.PageBytes,
		maxMip:         snapshot.MaxMip,
		feedbackWindow: snapshot.FeedbackWindow,
		maxPending:     snapshot.MaxPending,
		bias:           snapshot.Bias,
		seq:            snapshot.Seq,
		maxFrame:       snapshot.MaxFrame,
		hits:           snapshot.Hits,
		misses:         snapshot.Misses,
		commits:        snapshot.Commits,
		evictions:      snapshot.Evictions,
		feedbackEvents: snapshot.FeedbackEvents,
		restores:       snapshot.Restores,
		residents:      make(map[vtKey]*vtResident, len(snapshot.Resident)),
		pendingByKey:   make(map[vtKey]*vtPending, len(snapshot.Pending)),
		pendingByID:    make(map[uint64]*vtPending, len(snapshot.Pending)),
		usedFrames:     make(map[int]bool, len(snapshot.Resident)+len(snapshot.Pending)),
		lru:            list.New(),
		lruElems:       make(map[vtKey]*list.Element, len(snapshot.Resident)),
		feedback:       make(map[vtKey]map[uint64]int),
	}

	if len(snapshot.Pending) > state.maxPending ||
		len(snapshot.Resident)+len(snapshot.Pending) > state.slots {
		return nil, ErrBadSnapshot
	}

	lruOrder := make([]vtKey, len(snapshot.Resident))
	lruSeen := make([]bool, len(snapshot.Resident))
	for _, resident := range snapshot.Resident {
		if resident.Mip > state.maxMip || resident.Frame < 0 || resident.Frame >= state.slots {
			return nil, ErrBadSnapshot
		}
		if resident.LRU < 0 || resident.LRU >= len(snapshot.Resident) || lruSeen[resident.LRU] {
			return nil, ErrBadSnapshot
		}
		key := vtKey{page: PageID{X: resident.X, Y: resident.Y}, mip: resident.Mip}
		if _, exists := state.residents[key]; exists {
			return nil, ErrBadSnapshot
		}
		if state.usedFrames[resident.Frame] {
			return nil, ErrBadSnapshot
		}
		state.residents[key] = &vtResident{key: key, frame: resident.Frame}
		state.usedFrames[resident.Frame] = true
		lruOrder[resident.LRU] = key
		lruSeen[resident.LRU] = true
	}
	for _, key := range lruOrder {
		state.lruElems[key] = state.lru.PushBack(key)
	}

	if len(state.residents)+int(state.evictions) != int(state.commits) {
		return nil, ErrBadSnapshot
	}

	for _, pending := range snapshot.Pending {
		if pending.ID == 0 || pending.ID > state.seq ||
			pending.Mip > state.maxMip ||
			pending.Frame < 0 || pending.Frame >= state.slots {
			return nil, ErrBadSnapshot
		}
		key := vtKey{page: PageID{X: pending.X, Y: pending.Y}, mip: pending.Mip}
		if _, exists := state.residents[key]; exists {
			return nil, ErrBadSnapshot
		}
		if _, exists := state.pendingByKey[key]; exists {
			return nil, ErrBadSnapshot
		}
		if _, exists := state.pendingByID[pending.ID]; exists {
			return nil, ErrBadSnapshot
		}
		if state.usedFrames[pending.Frame] {
			return nil, ErrBadSnapshot
		}
		record := &vtPending{id: pending.ID, key: key, frame: pending.Frame}
		state.pendingByKey[key] = record
		state.pendingByID[record.id] = record
		state.usedFrames[pending.Frame] = true
	}

	if state.hits > state.seq || state.misses > state.seq || state.hits+state.misses != state.seq {
		return nil, ErrBadSnapshot
	}
	if state.commits > state.misses ||
		uint64(len(state.pendingByID)) != state.misses-state.commits {
		return nil, ErrBadSnapshot
	}

	currentWindow := state.maxFrame / state.feedbackWindow
	minimumWindow := uint64(0)
	if currentWindow >= FeedbackRetentionWindows-1 {
		minimumWindow = currentWindow - (FeedbackRetentionWindows - 1)
	}
	feedbackRecords := 0
	currentWindowSeen := false
	for _, record := range snapshot.Feedback {
		if record.Mip > state.maxMip || record.Count != 1 || record.Window > currentWindow {
			return nil, ErrBadSnapshot
		}
		if record.Window < minimumWindow {
			return nil, ErrBadSnapshot
		}
		key := vtKey{page: PageID{X: record.X, Y: record.Y}, mip: record.Mip}
		windows := state.feedback[key]
		if windows == nil {
			windows = make(map[uint64]int)
			state.feedback[key] = windows
		}
		if _, exists := windows[record.Window]; exists {
			return nil, ErrBadSnapshot
		}
		windows[record.Window] = record.Count
		feedbackRecords++
		if record.Window == currentWindow {
			currentWindowSeen = true
		}
	}
	if uint64(feedbackRecords) > state.feedbackEvents {
		return nil, ErrBadSnapshot
	}
	if state.feedbackEvents > 0 && !currentWindowSeen {
		return nil, ErrBadSnapshot
	}
	if state.feedbackEvents == 0 && feedbackRecords != 0 {
		return nil, ErrBadSnapshot
	}

	return state, nil
}

// Stats returns the aggregated counters of the page table.
func (v *VtPageTable) Stats() VtStats {
	s := v.state
	s.mu.Lock()
	defer s.mu.Unlock()
	return VtStats{
		Resident:       len(s.residents),
		Slots:          s.slots,
		Hits:           s.hits,
		Misses:         s.misses,
		Commits:        s.commits,
		Evictions:      s.evictions,
		FeedbackEvents: s.feedbackEvents,
		Bias:           s.bias,
		Restores:       s.restores,
		Seq:            s.seq,
	}
}
