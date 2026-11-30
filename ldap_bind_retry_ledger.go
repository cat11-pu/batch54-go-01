package task

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrInvalidInput           = errors.New("invalid input")
	ErrAttemptNotFound        = errors.New("attempt not found")
	ErrTerminal               = errors.New("terminal bind result")
	ErrBackoffPending         = errors.New("retry backoff not elapsed")
	ErrNotScheduled           = errors.New("attempt is not waiting for retry")
	ErrBudgetExhausted        = errors.New("retry budget exhausted")
	ErrReferralLoop           = errors.New("referral loop detected")
	ErrReferralBudgetExceeded = errors.New("referral hop budget exceeded")
	ErrRebindRequired         = errors.New("rebind required")
	ErrConnNotFound           = errors.New("connection binding not found")
	ErrConnMismatch           = errors.New("connection mismatch")
	ErrInvalidState           = errors.New("invalid attempt state")
)

// RetryClass 是对目录返回结果码的处置分类。
type RetryClass string

const (
	RetryClassSuccess   RetryClass = "success"
	RetryClassRetryable RetryClass = "retryable"
	RetryClassTerminal  RetryClass = "terminal"
	RetryClassReferral  RetryClass = "referral"
)

// BindState 是绑定台账的状态。
type BindState string

const (
	BindStateNew            BindState = "new"
	BindStateRetryScheduled BindState = "retry_scheduled"
	BindStateBound          BindState = "bound"
	BindStateFailedTerminal BindState = "failed_terminal"
)

const (
	retryBudget     = 4
	maxReferralHops = 3
	backoffBase     = 100 * time.Millisecond
	backoffCap      = 2 * time.Second
	rebindIdleLimit = 300 * time.Second
)

// BindAttempt 是一次绑定尝试的台账快照。
type BindAttempt struct {
	ID             string
	ConnID         string
	DN             string
	State          BindState
	LastCode       int
	RetryRemaining int
	ReferralHops   int
	NextRetryAt    time.Time
}

// ConnBinding 记录连接当前持有的绑定身份。
type ConnBinding struct {
	ConnID  string
	DN      string
	BoundAt time.Time
}

// RetryState 是台账的完整可持久化视图。
type RetryState struct {
	Attempts         []BindAttempt
	VisitedReferrals map[string][]string
	Bindings         []ConnBinding
}

// BindRetryLedger 维护绑定尝试的状态机、重试预算与连接复用判定。
type BindRetryLedger struct {
	mu       sync.Mutex
	clock    func() time.Time
	seq      int
	attempts map[string]*BindAttempt
	visited  map[string]map[string]bool
	bindings map[string]*ConnBinding
}

// NewBindRetryLedger 创建台账，clock 为 nil 时使用系统时钟。
func NewBindRetryLedger(clock func() time.Time) *BindRetryLedger {
	if clock == nil {
		clock = time.Now
	}
	return &BindRetryLedger{
		clock:    clock,
		attempts: make(map[string]*BindAttempt),
		visited:  make(map[string]map[string]bool),
		bindings: make(map[string]*ConnBinding),
	}
}

// Begin 登记一次新的绑定尝试。
func (l *BindRetryLedger) Begin(connID, dn string, password []byte) (BindAttempt, error) {
	if connID == "" || dn == "" {
		return BindAttempt{}, ErrInvalidInput
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	l.seq++
	id := fmt.Sprintf("attempt-%d", l.seq)
	for {
		if _, exists := l.attempts[id]; !exists {
			break
		}
		l.seq++
		id = fmt.Sprintf("attempt-%d", l.seq)
	}

	attempt := &BindAttempt{
		ID:             id,
		ConnID:         connID,
		DN:             dn,
		State:          BindStateNew,
		RetryRemaining: retryBudget,
	}
	l.attempts[id] = attempt
	l.visited[id] = map[string]bool{}
	return *attempt, nil
}

// Classify 把目录结果码归入处置类别。
func (l *BindRetryLedger) Classify(code int) RetryClass {
	switch code {
	case 0:
		return RetryClassSuccess
	case 3, 51, 52:
		return RetryClassRetryable
	case 10:
		return RetryClassReferral
	default:
		return RetryClassTerminal
	}
}

// Record 登记一次绑定的结果码并推进状态机。
func (l *BindRetryLedger) Record(attemptID string, code int) (BindAttempt, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[attemptID]
	if !ok {
		return BindAttempt{}, ErrAttemptNotFound
	}
	if attempt.State != BindStateNew {
		return *attempt, ErrInvalidState
	}

	attempt.LastCode = code
	switch l.Classify(code) {
	case RetryClassSuccess:
		if err := l.markBoundLocked(attempt, attempt.ConnID); err != nil {
			return *attempt, err
		}
	case RetryClassRetryable:
		if attempt.RetryRemaining <= 0 {
			attempt.State = BindStateFailedTerminal
			attempt.NextRetryAt = time.Time{}
			return *attempt, ErrBudgetExhausted
		}
		attempt.RetryRemaining--
		n := retryBudget - attempt.RetryRemaining - 1
		backoff := backoffBase << n
		if backoff <= 0 || backoff > backoffCap {
			backoff = backoffCap
		}
		attempt.State = BindStateRetryScheduled
		attempt.NextRetryAt = l.clock().Add(backoff)
	case RetryClassTerminal:
		attempt.State = BindStateFailedTerminal
		attempt.NextRetryAt = time.Time{}
		return *attempt, ErrTerminal
	case RetryClassReferral:
		// referral 不是失败：保持 new 状态，不扣预算、不安排退避。
	}
	return *attempt, nil
}

// Next 在退避到期后允许发起下一次重试。
func (l *BindRetryLedger) Next(attemptID string) (BindAttempt, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[attemptID]
	if !ok {
		return BindAttempt{}, ErrAttemptNotFound
	}
	if attempt.State != BindStateRetryScheduled {
		return *attempt, ErrNotScheduled
	}
	if l.clock().Before(attempt.NextRetryAt) {
		return *attempt, ErrBackoffPending
	}

	attempt.State = BindStateNew
	attempt.NextRetryAt = time.Time{}
	return *attempt, nil
}

// FollowReferral 追逐一次 referral 跳转。
func (l *BindRetryLedger) FollowReferral(attemptID, url string) (BindAttempt, error) {
	if url == "" {
		return BindAttempt{}, ErrInvalidInput
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[attemptID]
	if !ok {
		return BindAttempt{}, ErrAttemptNotFound
	}
	if attempt.State != BindStateNew && attempt.State != BindStateRetryScheduled {
		return *attempt, ErrInvalidState
	}

	seen := l.visited[attemptID]
	if seen == nil {
		seen = map[string]bool{}
		l.visited[attemptID] = seen
	}
	if seen[url] {
		return *attempt, ErrReferralLoop
	}
	if attempt.ReferralHops >= maxReferralHops {
		return *attempt, ErrReferralBudgetExceeded
	}

	seen[url] = true
	attempt.ReferralHops++
	return *attempt, nil
}

// MarkBound 标记尝试成功并登记连接绑定。
func (l *BindRetryLedger) MarkBound(attemptID string, connID string) error {
	if connID == "" {
		return ErrInvalidInput
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[attemptID]
	if !ok {
		return ErrAttemptNotFound
	}
	if attempt.ConnID != connID {
		return ErrConnMismatch
	}
	return l.markBoundLocked(attempt, connID)
}

// markBoundLocked 是 MarkBound 与成功结果码 0 共用的登记路径，调用方须持有锁。
func (l *BindRetryLedger) markBoundLocked(attempt *BindAttempt, connID string) error {
	if attempt.State != BindStateNew && attempt.State != BindStateRetryScheduled {
		return ErrInvalidState
	}
	attempt.State = BindStateBound
	attempt.NextRetryAt = time.Time{}
	l.bindings[connID] = &ConnBinding{
		ConnID:  connID,
		DN:      attempt.DN,
		BoundAt: l.clock(),
	}
	return nil
}

// Reuse 判断连接能否沿用现有绑定。
func (l *BindRetryLedger) Reuse(connID string, dn string) error {
	if connID == "" || dn == "" {
		return ErrInvalidInput
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	binding, ok := l.bindings[connID]
	if !ok {
		return ErrConnNotFound
	}
	if binding.DN != dn {
		return ErrRebindRequired
	}
	if l.clock().Sub(binding.BoundAt) > rebindIdleLimit {
		return ErrRebindRequired
	}
	return nil
}

// RetryRemaining 返回剩余重试预算。
func (l *BindRetryLedger) RetryRemaining(attemptID string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[attemptID]
	if !ok {
		return 0, ErrAttemptNotFound
	}
	return attempt.RetryRemaining, nil
}

// State 返回尝试当前状态。
func (l *BindRetryLedger) State(attemptID string) (BindState, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	attempt, ok := l.attempts[attemptID]
	if !ok {
		return BindState(""), ErrAttemptNotFound
	}
	return attempt.State, nil
}

// Attempts 返回台账中的尝试数量。
func (l *BindRetryLedger) Attempts() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.attempts)
}

// Snapshot 导出台账的完整视图。
func (l *BindRetryLedger) Snapshot() (RetryState, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	state := RetryState{
		Attempts:         make([]BindAttempt, 0, len(l.attempts)),
		VisitedReferrals: make(map[string][]string, len(l.visited)),
		Bindings:         make([]ConnBinding, 0, len(l.bindings)),
	}
	for _, attempt := range l.attempts {
		state.Attempts = append(state.Attempts, *attempt)
	}
	sort.Slice(state.Attempts, func(i, j int) bool {
		return state.Attempts[i].ID < state.Attempts[j].ID
	})

	for attemptID, seen := range l.visited {
		urls := make([]string, 0, len(seen))
		for url := range seen {
			urls = append(urls, url)
		}
		sort.Strings(urls)
		state.VisitedReferrals[attemptID] = urls
	}

	for _, binding := range l.bindings {
		state.Bindings = append(state.Bindings, *binding)
	}
	sort.Slice(state.Bindings, func(i, j int) bool {
		return state.Bindings[i].ConnID < state.Bindings[j].ConnID
	})
	return state, nil
}

// Restore 用给定时视图覆盖台账。
func (l *BindRetryLedger) Restore(state RetryState) error {
	attempts := make(map[string]*BindAttempt, len(state.Attempts))
	visited := make(map[string]map[string]bool, len(state.VisitedReferrals))
	bindings := make(map[string]*ConnBinding, len(state.Bindings))
	maxSeq := 0

	for _, attempt := range state.Attempts {
		if attempt.ID == "" || attempt.ConnID == "" || attempt.DN == "" {
			return ErrInvalidInput
		}
		if !isValidBindState(attempt.State) {
			return ErrInvalidInput
		}
		if attempt.RetryRemaining < 0 || attempt.ReferralHops < 0 {
			return ErrInvalidInput
		}
		if _, exists := attempts[attempt.ID]; exists {
			return ErrInvalidInput
		}
		copied := attempt
		attempts[attempt.ID] = &copied
		visited[attempt.ID] = map[string]bool{}
		if seq := parseAttemptSeq(attempt.ID); seq > maxSeq {
			maxSeq = seq
		}
	}

	for attemptID, urls := range state.VisitedReferrals {
		if attemptID == "" {
			return ErrInvalidInput
		}
		seen := visited[attemptID]
		if seen == nil {
			seen = map[string]bool{}
			visited[attemptID] = seen
		}
		for _, url := range urls {
			if url == "" {
				return ErrInvalidInput
			}
			seen[url] = true
		}
	}

	for _, binding := range state.Bindings {
		if binding.ConnID == "" || binding.DN == "" {
			return ErrInvalidInput
		}
		copied := binding
		bindings[binding.ConnID] = &copied
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.attempts = attempts
	l.visited = visited
	l.bindings = bindings
	if l.seq < maxSeq {
		l.seq = maxSeq
	}
	return nil
}

func isValidBindState(state BindState) bool {
	switch state {
	case BindStateNew, BindStateRetryScheduled, BindStateBound, BindStateFailedTerminal:
		return true
	default:
		return false
	}
}

func parseAttemptSeq(id string) int {
	var seq int
	if _, err := fmt.Sscanf(id, "attempt-%d", &seq); err != nil {
		return 0
	}
	return seq
}
