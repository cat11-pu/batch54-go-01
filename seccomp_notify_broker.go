package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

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
func (a Action) String() string { return "" }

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
func (t NotifyTicket) ID() TicketID { return 0 }

// PID 返回票据绑定的目标进程。
func (t NotifyTicket) PID() uint32 { return 0 }

// BrokerConfig 是 broker 的配置。
type BrokerConfig struct {
	QueueDepth int
}

// Broker 负责分发用户通知并管理回复生命周期。
type Broker struct {
	cfg BrokerConfig
}

// NewBroker 创建 broker。
func NewBroker(cfg BrokerConfig) *Broker { return &Broker{cfg: cfg} }

// QueueDepth 返回生效的队列深度。
func (b *Broker) QueueDepth() int { return 0 }

// Register 为目标进程注册唯一的监听器。
func (b *Broker) Register(pid uint32) (NotifyTicket, error) {
	return NotifyTicket{}, errNotImplemented
}

// Wait 在票据有效期内取出一条待处理通知。
func (b *Broker) Wait(t TicketID, d time.Duration) (Request, error) {
	return Request{}, errNotImplemented
}

// Reply 对一条通知给出处置。
func (b *Broker) Reply(id uint64, act Action) error { return errNotImplemented }

// InjectFD 在回复前为目标进程注入一个文件描述符。
func (b *Broker) InjectFD(id uint64, fd, targetFD int) error { return errNotImplemented }

// Cancel 撤销目标进程的监听器。
func (b *Broker) Cancel(pid uint32) error { return errNotImplemented }

// Exit 报告目标进程已经退出。
func (b *Broker) Exit(pid uint32) error { return errNotImplemented }

// Pending 返回已投递但未回复的请求数量。
func (b *Broker) Pending() int { return 0 }

// Listener 返回目标进程当前的监听器编号。
func (b *Broker) Listener(pid uint32) (ListenerID, bool) { return 0, false }

// Deliver 向已注册的目标进程投递一条通知并返回其编号。
func (b *Broker) Deliver(pid uint32, req Request) (uint64, error) { return 0, errNotImplemented }

// Resolve 查询一条尚未回复的通知。
func (b *Broker) Resolve(id uint64) (Request, bool) { return Request{}, false }

// InjectedFDs 返回一条通知上已注入的目标侧描述符。
func (b *Broker) InjectedFDs(id uint64) ([]int, error) { return nil, errNotImplemented }
