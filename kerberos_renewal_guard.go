package task

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrInvalidInput         = errors.New("invalid input")
	ErrTicketNotFound       = errors.New("ticket not found")
	ErrNotRenewable         = errors.New("ticket is not renewable")
	ErrTooEarly             = errors.New("renewal window not open")
	ErrTicketExpired        = errors.New("ticket expired")
	ErrPrincipalMismatch    = errors.New("principal mismatch")
	ErrClockSkew            = errors.New("authenticator clock skew")
	ErrAuthenticatorReplay  = errors.New("authenticator replay")
	ErrKeyGenerationInvalid = errors.New("invalid key generation")
	ErrKeyGenerationStale   = errors.New("ticket key generation is stale")
)

// 票据状态机的取值。
const (
	TicketStateIssued        = "issued"
	TicketStateRenewalWindow = "renewal_window"
	TicketStateRenewed       = "renewed"
	TicketStateExpired       = "expired"
)

const (
	defaultKeyGeneration = 1
	authenticatorWindow  = 300 * time.Second
)

// TicketRequest 是签发票据的输入。
type TicketRequest struct {
	Principal string
	Lifetime  time.Duration
	RenewTill time.Duration
	Renewable bool
}

// RenewableTicket 是可续期票据的台账视图。
type RenewableTicket struct {
	ID            string
	Principal     string
	Blob          string
	Lifetime      time.Duration
	StartTime     time.Time
	EndTime       time.Time
	RenewTill     time.Time
	Renewable     bool
	KeyGeneration int
	State         string
}

// Authenticator 是续期时提交的认证器。
type Authenticator struct {
	Principal string
	Timestamp time.Time
	Usec      int
}

// ReplayEntry 是重放缓存中的一条认证器记录。
type ReplayEntry struct {
	Principal string
	Timestamp time.Time
	Usec      int
	ExpiresAt time.Time
}

// RenewalState 是票据与重放缓存的完整可持久化视图。
type RenewalState struct {
	Tickets       []RenewableTicket
	Replay        []ReplayEntry
	KeyGeneration int
}

// RenewalGuard 维护票据生命周期、续期窗口与认证器重放缓存。
type RenewalGuard struct {
	mu       sync.Mutex
	clock    func() time.Time
	seq      int
	keyGen   int
	tickets  map[string]*RenewableTicket
	byBlob   map[string]string
	replayed map[string]*ReplayEntry
}

// NewRenewalGuard 创建续期管理器，clock 为 nil 时使用系统时钟。
func NewRenewalGuard(clock func() time.Time) *RenewalGuard {
	if clock == nil {
		clock = time.Now
	}
	return &RenewalGuard{
		clock:    clock,
		keyGen:   defaultKeyGeneration,
		tickets:  make(map[string]*RenewableTicket),
		byBlob:   make(map[string]string),
		replayed: make(map[string]*ReplayEntry),
	}
}

// Issue 签发一张新票据。
func (g *RenewalGuard) Issue(req TicketRequest) (RenewableTicket, error) {
	if req.Principal == "" || req.Lifetime <= 0 {
		return RenewableTicket{}, ErrInvalidInput
	}
	if req.Renewable && req.RenewTill <= req.Lifetime {
		return RenewableTicket{}, ErrInvalidInput
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.clock()
	g.seq++
	id := fmt.Sprintf("tkt-%d", g.seq)
	for _, taken := g.tickets[id]; taken; _, taken = g.tickets[id] {
		g.seq++
		id = fmt.Sprintf("tkt-%d", g.seq)
	}
	tk := &RenewableTicket{
		ID:            id,
		Principal:     req.Principal,
		Blob:          fmt.Sprintf("blob-%d", g.seq),
		Lifetime:      req.Lifetime,
		StartTime:     now,
		EndTime:       now.Add(req.Lifetime),
		Renewable:     req.Renewable,
		KeyGeneration: g.keyGen,
		State:         TicketStateIssued,
	}
	if req.Renewable {
		tk.RenewTill = now.Add(req.RenewTill)
	}
	g.tickets[tk.ID] = tk
	g.byBlob[tk.Blob] = tk.ID
	return *tk, nil
}

// Renew 用票据与认证器发起续期。
func (g *RenewalGuard) Renew(ticketBlob string, auth Authenticator) (RenewableTicket, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.clock()
	id, ok := g.byBlob[ticketBlob]
	if !ok {
		return RenewableTicket{}, ErrTicketNotFound
	}
	tk := g.tickets[id]
	if !tk.Renewable {
		return RenewableTicket{}, ErrNotRenewable
	}
	if auth.Principal != tk.Principal {
		return RenewableTicket{}, ErrPrincipalMismatch
	}
	if tk.KeyGeneration != g.keyGen {
		return RenewableTicket{}, ErrKeyGenerationStale
	}
	if err := g.checkSkewLocked(now, auth.Timestamp); err != nil {
		return RenewableTicket{}, err
	}
	if g.isReplayLocked(auth.Principal, auth.Timestamp, auth.Usec, now) {
		return RenewableTicket{}, ErrAuthenticatorReplay
	}
	if tk.State == TicketStateExpired || !now.Before(tk.EndTime) {
		tk.State = TicketStateExpired
		return RenewableTicket{}, ErrTicketExpired
	}
	half := tk.StartTime.Add(tk.Lifetime / 2)
	if now.Before(half) {
		return RenewableTicket{}, ErrTooEarly
	}

	tk.StartTime = now
	tk.EndTime = now.Add(tk.Lifetime)
	if tk.EndTime.After(tk.RenewTill) {
		tk.EndTime = tk.RenewTill
	}
	tk.State = TicketStateRenewed
	g.registerReplayLocked(auth.Principal, auth.Timestamp, auth.Usec)
	return *tk, nil
}

// CheckReplay 校验并登记一个认证器。
func (g *RenewalGuard) CheckReplay(principal string, ts time.Time, usec int) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.clock()
	if err := g.checkSkewLocked(now, ts); err != nil {
		return err
	}
	if g.isReplayLocked(principal, ts, usec, now) {
		return ErrAuthenticatorReplay
	}
	g.registerReplayLocked(principal, ts, usec)
	return nil
}

// SetKeyGeneration 提升密钥世代，旧世代票据需要重新签发。
func (g *RenewalGuard) SetKeyGeneration(gen int) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if gen <= g.keyGen {
		return ErrKeyGenerationInvalid
	}
	g.keyGen = gen
	return nil
}

// Expire 把到期票据置为过期并返回其 ID。
func (g *RenewalGuard) Expire(now time.Time) []string {
	g.mu.Lock()
	defer g.mu.Unlock()

	var expired []string
	for _, tk := range g.tickets {
		if tk.State == TicketStateExpired {
			continue
		}
		if !now.Before(tk.EndTime) {
			tk.State = TicketStateExpired
			expired = append(expired, tk.ID)
		}
	}
	sort.Strings(expired)
	return expired
}

// Remaining 返回票据距到期的剩余时间。
func (g *RenewalGuard) Remaining(ticketID string) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()

	tk, ok := g.tickets[ticketID]
	if !ok {
		return 0
	}
	rem := tk.EndTime.Sub(g.clock())
	if rem < 0 {
		return 0
	}
	return rem
}

// Tickets 返回票据数量。
func (g *RenewalGuard) Tickets() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.tickets)
}

// Ticket 按 ID 查询票据。
func (g *RenewalGuard) Ticket(ticketID string) (RenewableTicket, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	tk, ok := g.tickets[ticketID]
	if !ok {
		return RenewableTicket{}, false
	}
	return *tk, true
}

// Snapshot 导出票据与重放缓存。
func (g *RenewalGuard) Snapshot() (RenewalState, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	state := RenewalState{KeyGeneration: g.keyGen}
	for _, tk := range g.tickets {
		state.Tickets = append(state.Tickets, *tk)
	}
	for _, entry := range g.replayed {
		state.Replay = append(state.Replay, *entry)
	}
	return state, nil
}

// Restore 用给定视图覆盖内部状态。
func (g *RenewalGuard) Restore(state RenewalState) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	tickets := make(map[string]*RenewableTicket, len(state.Tickets))
	byBlob := make(map[string]string, len(state.Tickets))
	for _, tk := range state.Tickets {
		copied := tk
		if prev, ok := g.tickets[copied.ID]; ok && prev.RenewTill.After(copied.RenewTill) {
			copied.RenewTill = prev.RenewTill
		}
		tickets[copied.ID] = &copied
		byBlob[copied.Blob] = copied.ID
	}
	replayed := make(map[string]*ReplayEntry, len(state.Replay))
	for _, entry := range state.Replay {
		copied := entry
		replayed[replayKey(copied.Principal, copied.Timestamp, copied.Usec)] = &copied
	}
	g.tickets = tickets
	g.byBlob = byBlob
	g.replayed = replayed
	if state.KeyGeneration > g.keyGen {
		g.keyGen = state.KeyGeneration
	}
	if g.seq < len(tickets) {
		g.seq = len(tickets)
	}
	return nil
}

func (g *RenewalGuard) checkSkewLocked(now, ts time.Time) error {
	skew := now.Sub(ts)
	if skew < 0 {
		skew = -skew
	}
	if skew > authenticatorWindow {
		return ErrClockSkew
	}
	return nil
}

func replayKey(principal string, ts time.Time, usec int) string {
	return fmt.Sprintf("%s|%d|%d", principal, ts.UnixNano(), usec)
}

func (g *RenewalGuard) isReplayLocked(principal string, ts time.Time, usec int, now time.Time) bool {
	for key, entry := range g.replayed {
		if !now.Before(entry.ExpiresAt) {
			delete(g.replayed, key)
		}
	}
	_, ok := g.replayed[replayKey(principal, ts, usec)]
	return ok
}

func (g *RenewalGuard) registerReplayLocked(principal string, ts time.Time, usec int) {
	g.replayed[replayKey(principal, ts, usec)] = &ReplayEntry{
		Principal: principal,
		Timestamp: ts,
		Usec:      usec,
		ExpiresAt: ts.Add(authenticatorWindow),
	}
}
