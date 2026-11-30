package task

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrListenerBusy = errors.New("listener busy")
	ErrInvalidID    = errors.New("invalid id")
	ErrInvalidPID   = errors.New("invalid pid")
	ErrCanceled     = errors.New("canceled")
	ErrNoTask       = errors.New("no task")
	ErrTimeout      = errors.New("timeout")
	ErrQueueFull    = errors.New("queue full")
	ErrNoListener   = errors.New("no listener")
)

// Action 是监听器对一条通知给出的处置。
type Action int

const (
	ActionAllow Action = iota
	ActionDeny
	ActionKill
)

// String 返回动作名称。
func (a Action) String() string {
	switch a {
	case ActionAllow:
		return "allow"
	case ActionDeny:
		return "deny"
	case ActionKill:
		return "kill"
	default:
		return "unknown"
	}
}

// Request 是一条从目标进程上送的 seccomp 用户通知。
type Request struct {
	ID      uint64
	PID     uint32
	Syscall string
	Args    [6]uint64
}

// TicketID 是监听票据的编号。
type TicketID uint64

// ListenerID 是监听器的编号。
type ListenerID uint64

// NotifyTicket 是 Register 返回的监听票据。
type NotifyTicket struct {
	id  TicketID
	pid uint32
}

// ID 返回票据编号。
func (t NotifyTicket) ID() TicketID { return t.id }

// PID 返回票据绑定的目标进程。
func (t NotifyTicket) PID() uint32 { return t.pid }

// BrokerConfig 是 broker 的配置。
type BrokerConfig struct {
	QueueDepth int
}

// notification 保存一条已投递通知的完整生命周期状态。
type notification struct {
	req      Request
	pid      uint32
	action   Action
	replied  bool
	injected []int
}

// ticketState 跟踪一张监听票据的终结状态。
type ticketState struct {
	pid    uint32
	closed bool
	err    error
}

// pidState 是单个目标进程的注册上下文：独占监听器、FIFO 队列与等待方。
type pidState struct {
	active     bool
	listenerID ListenerID
	queue      []*notification
	cond       *sync.Cond
}

// Broker 负责分发用户通知并管理回复生命周期。
type Broker struct {
	mu      sync.Mutex
	cfg     BrokerConfig
	regs    map[uint32]*pidState
	tickets map[TicketID]*ticketState
	notes   map[uint64]*notification

	nextTicketID TicketID
	nextListener ListenerID
	nextNotifyID uint64
}

// NewBroker 创建 broker。
func NewBroker(cfg BrokerConfig) *Broker {
	if cfg.QueueDepth <= 0 {
		cfg.QueueDepth = 16
	}
	return &Broker{
		cfg:     cfg,
		regs:    make(map[uint32]*pidState),
		tickets: make(map[TicketID]*ticketState),
		notes:   make(map[uint64]*notification),
	}
}

// QueueDepth 返回生效的队列深度。
func (b *Broker) QueueDepth() int { return b.cfg.QueueDepth }

// Register 为目标进程注册唯一的监听器。
func (b *Broker) Register(pid uint32) (NotifyTicket, error) {
	if pid == 0 {
		return NotifyTicket{}, ErrInvalidPID
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if reg, ok := b.regs[pid]; ok && reg.active {
		return NotifyTicket{}, ErrListenerBusy
	}

	b.nextListener++
	listenerID := ListenerID(b.nextListener)

	reg, ok := b.regs[pid]
	if !ok {
		reg = &pidState{}
		reg.cond = sync.NewCond(&b.mu)
		b.regs[pid] = reg
	}
	reg.active = true
	reg.listenerID = listenerID

	b.nextTicketID++
	ticketID := b.nextTicketID
	b.tickets[ticketID] = &ticketState{pid: pid}

	return NotifyTicket{id: ticketID, pid: pid}, nil
}

// Listener 返回目标进程当前的监听器编号。
func (b *Broker) Listener(pid uint32) (ListenerID, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	reg, ok := b.regs[pid]
	if !ok || !reg.active {
		return 0, false
	}
	return reg.listenerID, true
}

// Deliver 向已注册的目标进程投递一条通知并返回其编号。
func (b *Broker) Deliver(pid uint32, req Request) (uint64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	reg, ok := b.regs[pid]
	if !ok || !reg.active {
		return 0, ErrNoListener
	}
	if len(reg.queue) >= b.cfg.QueueDepth {
		return 0, ErrQueueFull
	}

	b.nextNotifyID++
	id := b.nextNotifyID
	req.ID = id
	req.PID = pid

	note := &notification{req: req, pid: pid}
	b.notes[id] = note
	reg.queue = append(reg.queue, note)
	reg.cond.Signal()
	return id, nil
}

// Wait 在票据有效期内取出一条待处理通知。
func (b *Broker) Wait(t TicketID, d time.Duration) (Request, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	tk, ok := b.tickets[t]
	if !ok {
		return Request{}, ErrInvalidID
	}
	if tk.closed {
		return Request{}, tk.err
	}

	reg := b.regs[tk.pid]
	if reg == nil || !reg.active {
		return Request{}, tk.err
	}

	deadline := time.Now().Add(d)
	timer := time.AfterFunc(d, func() {
		b.mu.Lock()
		reg.cond.Broadcast()
		b.mu.Unlock()
	})
	defer timer.Stop()

	for len(reg.queue) == 0 {
		if tk.closed {
			return Request{}, tk.err
		}
		if !reg.active {
			return Request{}, tk.err
		}
		if !time.Now().Before(deadline) {
			return Request{}, ErrTimeout
		}
		reg.cond.Wait()
		if tk.closed {
			return Request{}, tk.err
		}
		if !reg.active {
			return Request{}, tk.err
		}
	}

	note := reg.queue[0]
	reg.queue = reg.queue[1:]
	return note.req, nil
}

// Reply 对一条通知给出处置。
func (b *Broker) Reply(id uint64, act Action) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	note, ok := b.notes[id]
	if !ok || note.replied {
		return ErrInvalidID
	}

	note.replied = true
	note.action = act
	delete(b.notes, id)
	return nil
}

// InjectFD 在回复前为目标进程注入一个文件描述符。
func (b *Broker) InjectFD(id uint64, fd, targetFD int) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	note, ok := b.notes[id]
	if !ok || note.replied {
		return ErrInvalidID
	}

	_ = fd
	note.injected = append(note.injected, targetFD)
	return nil
}

// Cancel 撤销目标进程的监听器。
func (b *Broker) Cancel(pid uint32) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	reg, ok := b.regs[pid]
	if !ok || !reg.active {
		return ErrNoTask
	}

	reg.active = false
	reg.listenerID = 0
	for _, tk := range b.tickets {
		if tk.pid == pid && !tk.closed {
			tk.closed = true
			tk.err = ErrCanceled
		}
	}
	reg.cond.Broadcast()
	return nil
}

// Exit 报告目标进程已经退出。
func (b *Broker) Exit(pid uint32) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	reg, ok := b.regs[pid]
	if !ok {
		return ErrNoTask
	}

	reg.active = false
	reg.listenerID = 0
	reg.queue = reg.queue[:0]
	for _, tk := range b.tickets {
		if tk.pid == pid && !tk.closed {
			tk.closed = true
			tk.err = ErrNoTask
		}
	}

	for id, note := range b.notes {
		if note.pid == pid {
			delete(b.notes, id)
		}
	}

	reg.cond.Broadcast()
	return nil
}

// Pending 返回已投递但未回复的请求数量。
func (b *Broker) Pending() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.notes)
}

// Resolve 查询一条尚未回复的通知。
func (b *Broker) Resolve(id uint64) (Request, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	note, ok := b.notes[id]
	if !ok || note.replied {
		return Request{}, false
	}
	return note.req, true
}

// InjectedFDs 返回一条通知上已注入的目标侧描述符。
func (b *Broker) InjectedFDs(id uint64) ([]int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	note, ok := b.notes[id]
	if !ok || note.replied {
		return nil, ErrInvalidID
	}

	out := make([]int, len(note.injected))
	copy(out, note.injected)
	return out, nil
}
