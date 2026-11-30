package task

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"sync"
)

var (
	ErrBadCredit       = errors.New("bad credit")
	ErrUnknownConn     = errors.New("unknown connection")
	ErrUnknownStream   = errors.New("unknown stream")
	ErrDuplicateStream = errors.New("duplicate stream")
	ErrStreamQuota     = errors.New("stream quota exceeded")
	ErrStreamExhausted = errors.New("stream credit exhausted")
	ErrConnExhausted   = errors.New("connection credit exhausted")
	ErrBadWindow       = errors.New("bad window")
	ErrCorruptSnapshot = errors.New("corrupt snapshot")
)

// CreditPolicy 是连接级与流级窗口的默认配置。
type CreditPolicy struct {
	ConnWindow        uint64
	StreamWindow      uint64
	MaxStreamsPerConn int
}

// StreamCredit 是一条流的额度视角。
type StreamCredit struct {
	ConnID   string
	StreamID string
	Limit    uint64
	Used     uint64
	Released uint64
}

// CreditStats 是流控额度的累计统计。
type CreditStats struct {
	Connections    int
	Streams        int
	Consumed       uint64
	Released       uint64
	Rejected       int
	BlockedCount   int
	PendingBlocked int
}

type streamState struct {
	limit    uint64
	used     uint64
	released uint64
	pending  bool
}

func (s *streamState) outstanding() uint64 {
	return s.used - s.released
}

type connState struct {
	window      uint64
	outstanding uint64
	streams     map[string]*streamState
	pending     int
}

// CreditGuard 持有连接窗口、流窗口与待发送标记。
type CreditGuard struct {
	mu sync.Mutex

	cfg   CreditPolicy
	conns map[string]*connState

	consumed     uint64
	released     uint64
	rejected     int
	blockedCount int
}

const snapshotVersion = 1

type snapshotStream struct {
	ID       string `json:"id"`
	Limit    uint64 `json:"limit"`
	Used     uint64 `json:"used"`
	Released uint64 `json:"released"`
	Pending  bool   `json:"pending"`
}

type snapshotConn struct {
	ID      string           `json:"id"`
	Window  uint64           `json:"window"`
	Streams []snapshotStream `json:"streams"`
}

type snapshotPayload struct {
	Policy       CreditPolicy   `json:"policy"`
	Connections  []snapshotConn `json:"connections"`
	Consumed     uint64         `json:"consumed"`
	Released     uint64         `json:"released"`
	Rejected     int            `json:"rejected"`
	BlockedCount int            `json:"blocked_count"`
}

type snapshotEnvelope struct {
	Version  int             `json:"version"`
	Checksum string          `json:"checksum"`
	Payload  json.RawMessage `json:"payload"`
}

func NewCreditGuard(cfg CreditPolicy) *CreditGuard {
	return &CreditGuard{
		cfg:   cfg,
		conns: make(map[string]*connState),
	}
}

func (g *CreditGuard) OpenStream(connID, streamID string) (StreamCredit, error) {
	if connID == "" || streamID == "" {
		return StreamCredit{}, ErrBadCredit
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	g.ensureMaps()

	conn := g.conns[connID]
	if conn == nil {
		conn = &connState{
			window:  g.cfg.ConnWindow,
			streams: make(map[string]*streamState),
		}
	}
	if _, exists := conn.streams[streamID]; exists {
		return StreamCredit{}, ErrDuplicateStream
	}
	if g.cfg.MaxStreamsPerConn > 0 && len(conn.streams) >= g.cfg.MaxStreamsPerConn {
		return StreamCredit{}, ErrStreamQuota
	}

	stream := &streamState{limit: g.cfg.StreamWindow}
	conn.streams[streamID] = stream
	g.conns[connID] = conn

	return StreamCredit{
		ConnID:   connID,
		StreamID: streamID,
		Limit:    stream.limit,
	}, nil
}

func (g *CreditGuard) Credit(connID, streamID string) (StreamCredit, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	stream, err := g.lookupStream(connID, streamID)
	if err != nil {
		return StreamCredit{}, err
	}
	return StreamCredit{
		ConnID:   connID,
		StreamID: streamID,
		Limit:    stream.limit,
		Used:     stream.used,
		Released: stream.released,
	}, nil
}

func (g *CreditGuard) Available(connID, streamID string) (uint64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	stream, err := g.lookupStream(connID, streamID)
	if err != nil {
		return 0, err
	}
	return stream.limit - stream.outstanding(), nil
}

func (g *CreditGuard) ConnAvailable(connID string) (uint64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	conn := g.conns[connID]
	if conn == nil {
		return 0, ErrUnknownConn
	}
	return conn.window - conn.outstanding, nil
}

func (g *CreditGuard) Consume(credit StreamCredit, n uint64) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if n == 0 {
		g.rejected++
		return ErrBadCredit
	}
	stream, err := g.lookupStream(credit.ConnID, credit.StreamID)
	if err != nil {
		g.rejected++
		return err
	}
	conn := g.conns[credit.ConnID]

	streamRemaining := stream.limit - stream.outstanding()
	if n > streamRemaining {
		g.rejected++
		return ErrStreamExhausted
	}
	connRemaining := conn.window - conn.outstanding
	if n > connRemaining {
		g.rejected++
		return ErrConnExhausted
	}

	stream.used += n
	conn.outstanding += n
	g.consumed += n
	return nil
}

func (g *CreditGuard) Release(credit StreamCredit, n uint64) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if n == 0 {
		return ErrBadCredit
	}
	stream, err := g.lookupStream(credit.ConnID, credit.StreamID)
	if err != nil {
		return err
	}
	conn := g.conns[credit.ConnID]

	released := n
	if outstanding := stream.outstanding(); released > outstanding {
		released = outstanding
	}
	stream.released += released
	conn.outstanding -= released
	g.released += released
	return nil
}

func (g *CreditGuard) Blocked(connID, streamID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	stream, err := g.lookupStream(connID, streamID)
	if err != nil {
		return err
	}
	conn := g.conns[connID]

	if !stream.pending {
		stream.pending = true
		conn.pending++
	}
	g.blockedCount++
	return nil
}

func (g *CreditGuard) PendingBlocked(connID string) int {
	g.mu.Lock()
	defer g.mu.Unlock()

	conn := g.conns[connID]
	if conn == nil {
		return 0
	}
	return conn.pending
}

func (g *CreditGuard) SetWindow(connID string, limit uint64) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	conn := g.conns[connID]
	if conn == nil {
		return ErrUnknownConn
	}
	if limit < conn.outstanding {
		return ErrBadWindow
	}
	conn.window = limit
	return nil
}

func (g *CreditGuard) CloseStream(credit StreamCredit) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	stream, err := g.lookupStream(credit.ConnID, credit.StreamID)
	if err != nil {
		return err
	}
	conn := g.conns[credit.ConnID]

	conn.outstanding -= stream.outstanding()
	if stream.pending {
		conn.pending--
	}
	delete(conn.streams, credit.StreamID)
	if len(conn.streams) == 0 {
		delete(g.conns, credit.ConnID)
	}
	return nil
}

func (g *CreditGuard) Snapshot() ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	payload := snapshotPayload{
		Policy:       g.cfg,
		Consumed:     g.consumed,
		Released:     g.released,
		Rejected:     g.rejected,
		BlockedCount: g.blockedCount,
	}

	connIDs := make([]string, 0, len(g.conns))
	for id := range g.conns {
		connIDs = append(connIDs, id)
	}
	sort.Strings(connIDs)

	payload.Connections = make([]snapshotConn, 0, len(connIDs))
	for _, connID := range connIDs {
		conn := g.conns[connID]
		streamIDs := make([]string, 0, len(conn.streams))
		for id := range conn.streams {
			streamIDs = append(streamIDs, id)
		}
		sort.Strings(streamIDs)

		sc := snapshotConn{
			ID:      connID,
			Window:  conn.window,
			Streams: make([]snapshotStream, 0, len(streamIDs)),
		}
		for _, streamID := range streamIDs {
			stream := conn.streams[streamID]
			sc.Streams = append(sc.Streams, snapshotStream{
				ID:       streamID,
				Limit:    stream.limit,
				Used:     stream.used,
				Released: stream.released,
				Pending:  stream.pending,
			})
		}
		payload.Connections = append(payload.Connections, sc)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	envelope := snapshotEnvelope{
		Version:  snapshotVersion,
		Checksum: hex.EncodeToString(sum[:]),
		Payload:  raw,
	}
	return json.Marshal(envelope)
}

func (g *CreditGuard) Restore(data []byte) error {
	if len(data) == 0 {
		return ErrCorruptSnapshot
	}

	var envelope snapshotEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return ErrCorruptSnapshot
	}
	if envelope.Version != snapshotVersion || envelope.Checksum == "" || len(envelope.Payload) == 0 {
		return ErrCorruptSnapshot
	}
	sum := sha256.Sum256(envelope.Payload)
	if !bytes.Equal([]byte(envelope.Checksum), []byte(hex.EncodeToString(sum[:]))) {
		return ErrCorruptSnapshot
	}

	var payload snapshotPayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		return ErrCorruptSnapshot
	}

	conns, err := validateSnapshot(payload)
	if err != nil {
		return ErrCorruptSnapshot
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	g.cfg = payload.Policy
	g.conns = conns
	g.consumed = payload.Consumed
	g.released = payload.Released
	g.rejected = payload.Rejected
	g.blockedCount = payload.BlockedCount
	return nil
}

func (g *CreditGuard) Stats() CreditStats {
	g.mu.Lock()
	defer g.mu.Unlock()

	stats := CreditStats{
		Connections:  len(g.conns),
		Consumed:     g.consumed,
		Released:     g.released,
		Rejected:     g.rejected,
		BlockedCount: g.blockedCount,
	}
	for _, conn := range g.conns {
		stats.Streams += len(conn.streams)
		stats.PendingBlocked += conn.pending
	}
	return stats
}

func (g *CreditGuard) ensureMaps() {
	if g.conns == nil {
		g.conns = make(map[string]*connState)
	}
}

func (g *CreditGuard) lookupStream(connID, streamID string) (*streamState, error) {
	conn := g.conns[connID]
	if conn == nil {
		return nil, ErrUnknownStream
	}
	stream := conn.streams[streamID]
	if stream == nil {
		return nil, ErrUnknownStream
	}
	return stream, nil
}

func validateSnapshot(payload snapshotPayload) (map[string]*connState, error) {
	if payload.Rejected < 0 || payload.BlockedCount < 0 {
		return nil, ErrCorruptSnapshot
	}
	if payload.Released > payload.Consumed {
		return nil, ErrCorruptSnapshot
	}

	conns := make(map[string]*connState, len(payload.Connections))
	for _, sc := range payload.Connections {
		if sc.ID == "" {
			return nil, ErrCorruptSnapshot
		}
		if _, exists := conns[sc.ID]; exists {
			return nil, ErrCorruptSnapshot
		}
		if len(sc.Streams) == 0 {
			return nil, ErrCorruptSnapshot
		}

		conn := &connState{
			window:  sc.Window,
			streams: make(map[string]*streamState, len(sc.Streams)),
		}
		var outstanding uint64
		for _, ss := range sc.Streams {
			if ss.ID == "" || ss.Released > ss.Used {
				return nil, ErrCorruptSnapshot
			}
			if _, exists := conn.streams[ss.ID]; exists {
				return nil, ErrCorruptSnapshot
			}

			stream := &streamState{
				limit:    ss.Limit,
				used:     ss.Used,
				released: ss.Released,
				pending:  ss.Pending,
			}
			streamOutstanding := stream.outstanding()
			if streamOutstanding > stream.limit {
				return nil, ErrCorruptSnapshot
			}
			if outstanding > ^uint64(0)-streamOutstanding {
				return nil, ErrCorruptSnapshot
			}
			outstanding += streamOutstanding
			conn.streams[ss.ID] = stream
			if stream.pending {
				conn.pending++
			}
		}
		if outstanding > sc.Window {
			return nil, ErrCorruptSnapshot
		}
		conn.outstanding = outstanding
		conns[sc.ID] = conn
	}
	return conns, nil
}
