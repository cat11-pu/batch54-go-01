package task

import (
	"errors"
	"time"
)

const (
	StateIdle         = "idle"
	StateStreaming    = "streaming"
	StateReconnecting = "reconnecting"
	StateStopped      = "stopped"

	// MinRingBytes 是环形推送缓冲允许的最小容量。
	MinRingBytes = 4096
	// MaxBackoff 是单次等待允许的最大值。
	MaxBackoff = 60 * time.Second
	// MaxJitterPercent 是抖动叠加比例的允许上限。
	MaxJitterPercent = 50
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidConfig   = errors.New("invalid push config")
	ErrAlreadyStarted  = errors.New("session already started")
	ErrNotStreaming    = errors.New("session not streaming")
	ErrNotReconnecting = errors.New("session not reconnecting")
	ErrInvalidFrame    = errors.New("invalid frame")
	ErrFrameTooLarge   = errors.New("frame larger than ring buffer")
	ErrTimestampRewind = errors.New("timestamp rewound")
	ErrInvalidRingCap  = errors.New("invalid ring capacity")
	ErrInvalidSession  = errors.New("invalid session id")
	ErrSnapshotCorrupt = errors.New("snapshot corrupt")
)

// EncodedFrame 是一帧已编码的数据。
type EncodedFrame struct {
	Seq      uint64
	PTS      int64
	DTS      int64
	Keyframe bool
	Data     []byte
}

// PushConfig 是推流会话的启动参数。
type PushConfig struct {
	BaseDelay     time.Duration
	Factor        float64
	Cap           time.Duration
	JitterPercent int
	MaxRetries    int
	RingBytes     int
}

// RetryPlan 是一次断线后的重连计划。
type RetryPlan struct {
	Attempt   int
	Delay     time.Duration
	Reconnect bool
}

// ResumeAction 是重连成功后需要执行的恢复动作。
type ResumeAction struct {
	SessionID            string
	ResendSequenceHeader bool
	RequestKeyframe      bool
	FromSeq              uint64
	Frames               int
}

// PushStats 是会话运行统计。
type PushStats struct {
	State       string
	Retries     int
	Dropped     int
	Queued      int
	QueuedBytes int
	Sent        int
}

// SessionSnapshot 是会话的完整可恢复状态。
type SessionSnapshot struct {
	State      string
	Attempt    int
	SessionID  string
	Config     PushConfig
	Ring       []EncodedFrame
	RingBytes  int
	Dropped    int
	Sent       int
	LastPTS    int64
	HasLastPTS bool
}

// PushSession 维护推流会话的缓冲、退避与恢复状态。
type PushSession struct {
	cfg PushConfig
}

// NewPushSession 构造一个未启动的推流会话。
func NewPushSession() *PushSession {
	return &PushSession{}
}

// Start 用给定参数启动会话。
func (s *PushSession) Start(cfg PushConfig) error {
	return errNotImplemented
}

// OnDisconnect 处理一次断线并给出重连计划。
func (s *PushSession) OnDisconnect(reason string) (RetryPlan, error) {
	return RetryPlan{}, errNotImplemented
}

// OnConnected 处理重连成功并给出恢复动作。
func (s *PushSession) OnConnected(sessionID string) (ResumeAction, error) {
	return ResumeAction{}, errNotImplemented
}

// Enqueue 把一帧放入环形缓冲。
func (s *PushSession) Enqueue(f EncodedFrame) error {
	return errNotImplemented
}

// DrainReady 取出可连续推送的帧。
func (s *PushSession) DrainReady() []EncodedFrame {
	return nil
}

// SetRingCap 设置环形缓冲的字节上限。
func (s *PushSession) SetRingCap(bytes int) error {
	return errNotImplemented
}

// Stats 返回会话运行统计。
func (s *PushSession) Stats() PushStats {
	return PushStats{}
}

// Snapshot 导出可恢复的会话状态。
func (s *PushSession) Snapshot() SessionSnapshot {
	return SessionSnapshot{}
}

// Restore 从快照恢复会话状态。
func (s *PushSession) Restore(snap SessionSnapshot) error {
	return errNotImplemented
}

// State 返回当前会话状态。
func (s *PushSession) State() string {
	return ""
}

// QueuedFrames 返回环形缓冲中的帧数。
func (s *PushSession) QueuedFrames() int {
	return 0
}
