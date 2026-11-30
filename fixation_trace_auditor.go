package task

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidEvent   = errors.New("invalid event")
	ErrOutOfWindow    = errors.New("event outside reorder window")
	ErrSubjectUnknown = errors.New("unknown subject")
)

// Level 是审计风险级别。
type Level string

const (
	LevelNone   Level = "none"
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

// 事件种类。
const (
	KindSessionCreated = "session_created"
	KindLogin          = "login"
	KindRotate         = "rotate"
	KindSetCookie      = "set_cookie"
	KindRequest        = "request"
)

// 发现种类。
const (
	FindingLoginIDEqual    = "login_id_equal"
	FindingSIDAdopted      = "client_sid_adopted"
	FindingDomainWidened   = "domain_widened"
	FindingMissingSecure   = "missing_secure"
	FindingMissingHTTPOnly = "missing_httponly"
	FindingRotationMissing = "rotation_missing"
	FindingStaleSession    = "stale_session_open"
)

// CookieAttrs 是需要审计的 Cookie 属性。
type CookieAttrs struct {
	Name     string
	Value    string
	Domain   string
	Path     string
	Secure   bool
	HTTPOnly bool
}

// Event 是会话事件流中的一条事件。
type Event struct {
	Kind    string
	Subject string
	Session string
	SID     string
	PrevID  string
	Cookie  CookieAttrs
	Seq     int
	At      time.Time
}

// Finding 是一条会话安全发现。
type Finding struct {
	Kind    string
	Subject string
	Session string
	Detail  string
}

// Report 是一个 subject 的审计结论。
type Report struct {
	Subject  string
	Level    Level
	Findings []Finding
	Events   int
}

// TraceConfig 控制事件保留上限与乱序容忍窗口。
type TraceConfig struct {
	MaxEvents     int
	ReorderWindow time.Duration
}

type subjectState struct {
	events    []Event
	latest    time.Time
	hasLatest bool
}

type eventKey struct {
	Kind         string
	Subject      string
	Session      string
	SID          string
	PrevID       string
	CookieName   string
	CookieValue  string
	CookieDomain string
	CookiePath   string
	CookieSecure bool
	CookieHTTP   bool
	Seq          int
	AtUnixNano   int64
}

// SessionTrace 按 subject 聚合会话事件并给出审计结论。
type SessionTrace struct {
	cfg TraceConfig

	mu       *sync.RWMutex
	subjects map[string]*subjectState
	seen     map[eventKey]struct{}
	total    int

	Subject  string
	events   []Event
	snapshot bool
}

// NewSessionTrace 创建会话事件审计器。
func NewSessionTrace(cfg TraceConfig) *SessionTrace {
	if cfg.MaxEvents <= 0 {
		cfg.MaxEvents = 512
	}
	if cfg.ReorderWindow <= 0 {
		cfg.ReorderWindow = 30 * time.Second
	}
	return &SessionTrace{
		cfg:      cfg,
		mu:       &sync.RWMutex{},
		subjects: make(map[string]*subjectState),
		seen:     make(map[eventKey]struct{}),
	}
}

// Ingest 写入一条会话事件。
func (t *SessionTrace) Ingest(ev Event) error {
	if !validKind(ev.Kind) || ev.Subject == "" {
		return ErrInvalidEvent
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.reorderRejectedLocked(ev) {
		return ErrOutOfWindow
	}
	t.ingestLocked(ev)
	return nil
}

func (t *SessionTrace) reorderRejectedLocked(ev Event) bool {
	st := t.subjects[ev.Subject]
	return st != nil && st.hasLatest && st.latest.Sub(ev.At) > t.cfg.ReorderWindow
}

func (t *SessionTrace) ingestLocked(ev Event) {
	st := t.subjects[ev.Subject]
	if st == nil {
		st = &subjectState{}
		t.subjects[ev.Subject] = st
	}

	st.events = append(st.events, ev)
	sortEvents(st.events)
	if !st.hasLatest || ev.At.After(st.latest) {
		st.latest = ev.At
		st.hasLatest = true
	}

	t.total++
	t.seen[eventFingerprint(ev)] = struct{}{}
	if len(st.events) > t.cfg.MaxEvents {
		drop := len(st.events) - t.cfg.MaxEvents
		st.events = append([]Event(nil), st.events[drop:]...)
		t.total -= drop
	}
}

// Audit 返回 subject 的事件快照与审计报告。
func (t *SessionTrace) Audit(subject string) (SessionTrace, Report, error) {
	t.mu.RLock()
	st := t.subjects[subject]
	if st == nil {
		t.mu.RUnlock()
		return SessionTrace{}, Report{}, ErrSubjectUnknown
	}
	events := cloneEvents(st.events)
	t.mu.RUnlock()

	findings := auditEvents(subject, events)
	report := Report{
		Subject:  subject,
		Level:    t.Score(Report{Subject: subject, Findings: findings, Events: len(events)}),
		Findings: findings,
		Events:   len(events),
	}
	snap := SessionTrace{
		cfg:      t.cfg,
		mu:       &sync.RWMutex{},
		subjects: make(map[string]*subjectState),
		seen:     make(map[eventKey]struct{}),
		Subject:  subject,
		events:   events,
		snapshot: true,
	}
	return snap, report, nil
}

// AdoptionCheck 判断会话是否采用了客户端预置的 SID。
func (t *SessionTrace) AdoptionCheck(session string) (bool, error) {
	t.mu.RLock()
	all := t.allEventsLocked()
	t.mu.RUnlock()

	related, known := relatedSessionEvents(all, session)
	if !known {
		return false, ErrSubjectUnknown
	}
	return adoptionDetected(related), nil
}

// RotationCheck 判断会话标识在登录或轮换后是否已变化。
func (t *SessionTrace) RotationCheck(session string) (bool, error) {
	t.mu.RLock()
	all := t.allEventsLocked()
	t.mu.RUnlock()

	related, known := relatedSessionEvents(all, session)
	if !known {
		return false, ErrSubjectUnknown
	}
	_, _, rotated := analyzeRotation(related)
	return rotated, nil
}

// CookieScopeCheck 返回会话 Cookie 的作用域类发现。
func (t *SessionTrace) CookieScopeCheck(session string) ([]Finding, error) {
	t.mu.RLock()
	all := t.allEventsLocked()
	t.mu.RUnlock()

	related, known := relatedSessionEvents(all, session)
	if !known {
		return nil, ErrSubjectUnknown
	}

	var findings []Finding
	seen := make(map[string]struct{})
	for _, ev := range related {
		if ev.Kind != KindSetCookie {
			continue
		}
		for _, f := range cookieFindings(ev.Subject, session, ev.Cookie) {
			appendFinding(&findings, seen, f)
		}
	}
	return findings, nil
}

// Score 按发现集合给出风险级别。
func (t *SessionTrace) Score(report Report) Level {
	level := LevelNone
	for _, f := range report.Findings {
		candidate := findingLevel(f.Kind)
		if levelRank(candidate) > levelRank(level) {
			level = candidate
		}
	}
	return level
}

// Events 返回 subject 的事件副本，按时间升序。
func (t *SessionTrace) Events(subject string) []Event {
	if t == nil {
		return nil
	}
	if t.snapshot {
		if subject != t.Subject {
			return nil
		}
		return cloneEvents(t.events)
	}

	t.mu.RLock()
	defer t.mu.RUnlock()
	st := t.subjects[subject]
	if st == nil {
		return nil
	}
	return cloneEvents(st.events)
}

// EventCount 返回当前保存的事件总数。
func (t *SessionTrace) EventCount() int {
	return t.Count()
}

// Count 返回当前保存的事件总数。
func (t *SessionTrace) Count() int {
	if t == nil {
		return 0
	}
	if t.snapshot {
		return len(t.events)
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.total
}

// Subjects 返回出现过的 subject，升序。
func (t *SessionTrace) Subjects() []string {
	if t == nil {
		return nil
	}
	if t.snapshot {
		if t.Subject == "" || len(t.events) == 0 {
			return nil
		}
		return []string{t.Subject}
	}

	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]string, 0, len(t.subjects))
	for subject := range t.subjects {
		out = append(out, subject)
	}
	sort.Strings(out)
	return out
}

// Reset 清空全部事件与索引。
func (t *SessionTrace) Reset() {
	if t == nil {
		return
	}
	if t.snapshot {
		t.events = nil
		t.Subject = ""
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	t.subjects = make(map[string]*subjectState)
	t.seen = make(map[eventKey]struct{})
	t.total = 0
}

// Replay 幂等重放一批事件。
func (t *SessionTrace) Replay(events []Event) error {
	validated := make([]Event, len(events))
	for i, ev := range events {
		if !validKind(ev.Kind) || ev.Subject == "" {
			return ErrInvalidEvent
		}
		validated[i] = ev
	}

	grouped := make(map[string][]Event)
	subjects := make([]string, 0)
	for _, ev := range validated {
		if _, ok := grouped[ev.Subject]; !ok {
			subjects = append(subjects, ev.Subject)
		}
		grouped[ev.Subject] = append(grouped[ev.Subject], ev)
	}
	for _, subject := range subjects {
		sortEvents(grouped[subject])
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	for _, subject := range subjects {
		for _, ev := range grouped[subject] {
			key := eventFingerprint(ev)
			if _, ok := t.seen[key]; ok {
				continue
			}
			st := t.subjects[ev.Subject]
			if st == nil {
				st = &subjectState{}
				t.subjects[ev.Subject] = st
			}
			if st.hasLatest && st.latest.Sub(ev.At) > t.cfg.ReorderWindow {
				return ErrOutOfWindow
			}
			t.ingestLocked(ev)
		}
	}
	return nil
}

func validKind(kind string) bool {
	switch kind {
	case KindSessionCreated, KindLogin, KindRotate, KindSetCookie, KindRequest:
		return true
	default:
		return false
	}
}

func eventFingerprint(ev Event) eventKey {
	return eventKey{
		Kind:         ev.Kind,
		Subject:      ev.Subject,
		Session:      ev.Session,
		SID:          ev.SID,
		PrevID:       ev.PrevID,
		CookieName:   ev.Cookie.Name,
		CookieValue:  ev.Cookie.Value,
		CookieDomain: ev.Cookie.Domain,
		CookiePath:   ev.Cookie.Path,
		CookieSecure: ev.Cookie.Secure,
		CookieHTTP:   ev.Cookie.HTTPOnly,
		Seq:          ev.Seq,
		AtUnixNano:   ev.At.UnixNano(),
	}
}

func sortEvents(events []Event) {
	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].At.Equal(events[j].At) {
			return events[i].At.Before(events[j].At)
		}
		return events[i].Seq < events[j].Seq
	})
}

func cloneEvents(events []Event) []Event {
	if len(events) == 0 {
		return nil
	}
	out := make([]Event, len(events))
	copy(out, events)
	return out
}

func (t *SessionTrace) allEventsLocked() []Event {
	var out []Event
	for _, st := range t.subjects {
		out = append(out, st.events...)
	}
	sortEvents(out)
	return out
}

func relatedSessionEvents(all []Event, session string) ([]Event, bool) {
	if session == "" {
		return nil, false
	}

	subjects := make(map[string]struct{})
	sids := make(map[string]struct{})
	known := false
	for _, ev := range all {
		if ev.Session != session {
			continue
		}
		known = true
		subjects[ev.Subject] = struct{}{}
		if ev.SID != "" {
			sids[ev.SID] = struct{}{}
		}
	}
	if !known {
		return nil, false
	}

	related := make([]Event, 0)
	for _, ev := range all {
		if ev.Session == session {
			related = append(related, ev)
			continue
		}
		if _, ok := subjects[ev.Subject]; !ok {
			continue
		}
		if _, ok := sids[ev.SID]; ok && ev.SID != "" {
			related = append(related, ev)
		}
	}
	sortEvents(related)
	return related, true
}

func adoptionDetected(events []Event) bool {
	for i, created := range events {
		if created.Kind != KindSessionCreated || created.SID == "" {
			continue
		}
		for j := 0; j < i; j++ {
			if events[j].Kind == KindRequest && events[j].SID == created.SID {
				return true
			}
		}
	}
	return false
}

func analyzeRotation(events []Event) (hasLogin, loginEqual, rotated bool) {
	current := ""
	for _, ev := range events {
		switch ev.Kind {
		case KindSessionCreated:
			if ev.SID != "" {
				current = ev.SID
			}
		case KindRequest:
			if ev.SID != "" && current == "" {
				current = ev.SID
			}
		case KindLogin:
			hasLogin = true
			prev := ev.PrevID
			if prev == "" {
				prev = current
			}
			if prev != "" && ev.SID != "" {
				if prev == ev.SID {
					loginEqual = true
				} else {
					rotated = true
				}
			}
			if ev.SID != "" {
				current = ev.SID
			}
		case KindRotate:
			prev := ev.PrevID
			if prev == "" {
				prev = current
			}
			if ev.SID != "" {
				if prev != "" && prev != ev.SID {
					rotated = true
				}
				current = ev.SID
			}
		}
	}
	return hasLogin, loginEqual, rotated
}

func staleSessionDetected(events []Event) (bool, string) {
	current := ""
	var oldSIDs []string
	for _, ev := range events {
		switch ev.Kind {
		case KindSessionCreated:
			if ev.SID != "" {
				current = ev.SID
			}
		case KindLogin:
			prev := ev.PrevID
			if prev == "" {
				prev = current
			}
			if prev != "" && ev.SID != "" && prev != ev.SID {
				oldSIDs = append(oldSIDs, prev)
			}
			if ev.SID != "" {
				current = ev.SID
			}
		case KindRotate:
			prev := ev.PrevID
			if prev == "" {
				prev = current
			}
			if prev != "" && ev.SID != "" && prev != ev.SID {
				oldSIDs = append(oldSIDs, prev)
			}
			if ev.SID != "" {
				current = ev.SID
			}
		case KindRequest:
			if ev.SID == "" {
				continue
			}
			for _, old := range oldSIDs {
				if ev.SID == old {
					return true, old
				}
			}
		case KindSetCookie:
			value := ev.Cookie.Value
			if value == "" {
				value = ev.SID
			}
			for _, old := range oldSIDs {
				if value == old {
					return true, old
				}
			}
		}
	}
	return false, ""
}

func auditEvents(subject string, events []Event) []Finding {
	var findings []Finding
	seen := make(map[string]struct{})

	groups := make(map[string][]Event)
	for _, ev := range events {
		if ev.Session != "" {
			groups[ev.Session] = append(groups[ev.Session], ev)
		}
	}

	sessions := make([]string, 0, len(groups))
	for session := range groups {
		sessions = append(sessions, session)
	}
	sort.Strings(sessions)

	for _, session := range sessions {
		group := enrichSessionGroup(events, session, groups[session])
		hasLogin, loginEqual, rotated := analyzeRotation(group)
		if loginEqual {
			appendFinding(&findings, seen, Finding{
				Kind:    FindingLoginIDEqual,
				Subject: subject,
				Session: session,
				Detail:  "session identifier unchanged across login",
			})
		}
		if hasLogin && !rotated && !loginEqual {
			appendFinding(&findings, seen, Finding{
				Kind:    FindingRotationMissing,
				Subject: subject,
				Session: session,
				Detail:  "login completed without session identifier rotation",
			})
		}
		if adoptionForSession(events, session) {
			appendFinding(&findings, seen, Finding{
				Kind:    FindingSIDAdopted,
				Subject: subject,
				Session: session,
				Detail:  "client-supplied SID was adopted by session_created",
			})
		}
		if stale, old := staleSessionDetected(group); stale {
			appendFinding(&findings, seen, Finding{
				Kind:    FindingStaleSession,
				Subject: subject,
				Session: session,
				Detail:  "old session identifier " + old + " remains active after rotation",
			})
		}
	}

	for _, ev := range events {
		if ev.Kind != KindSetCookie {
			continue
		}
		for _, f := range cookieFindings(subject, ev.Session, ev.Cookie) {
			appendFinding(&findings, seen, f)
		}
	}

	sortFindings(findings)
	return findings
}

func enrichSessionGroup(events []Event, session string, group []Event) []Event {
	sids := make(map[string]struct{})
	for _, ev := range group {
		if ev.SID != "" {
			sids[ev.SID] = struct{}{}
		}
	}
	for _, ev := range events {
		if ev.Session == session {
			continue
		}
		if _, ok := sids[ev.SID]; ok && ev.SID != "" {
			group = append(group, ev)
		}
	}
	sortEvents(group)
	return group
}

func adoptionForSession(events []Event, session string) bool {
	sids := make(map[string]struct{})
	for _, ev := range events {
		if ev.Session == session && ev.SID != "" {
			sids[ev.SID] = struct{}{}
		}
	}

	var related []Event
	for _, ev := range events {
		if ev.Session == session {
			related = append(related, ev)
			continue
		}
		if _, ok := sids[ev.SID]; ok && ev.SID != "" {
			related = append(related, ev)
		}
	}
	sortEvents(related)
	return adoptionDetected(related)
}

func cookieFindings(subject, session string, cookie CookieAttrs) []Finding {
	var out []Finding
	if widenedDomain(cookie.Domain) {
		out = append(out, Finding{
			Kind:    FindingDomainWidened,
			Subject: subject,
			Session: session,
			Detail:  "cookie domain " + strings.TrimSpace(cookie.Domain) + " widens session scope",
		})
	}
	if !cookie.Secure {
		out = append(out, Finding{
			Kind:    FindingMissingSecure,
			Subject: subject,
			Session: session,
			Detail:  "session cookie lacks Secure",
		})
	}
	if !cookie.HTTPOnly {
		out = append(out, Finding{
			Kind:    FindingMissingHTTPOnly,
			Subject: subject,
			Session: session,
			Detail:  "session cookie lacks HttpOnly",
		})
	}
	return out
}

func widenedDomain(domain string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return false
	}
	return strings.HasPrefix(domain, ".") ||
		strings.HasPrefix(domain, "*") ||
		strings.Contains(domain, "*")
}

func appendFinding(dst *[]Finding, seen map[string]struct{}, f Finding) {
	key := f.Kind + "\x00" + f.Subject + "\x00" + f.Session + "\x00" + f.Detail
	if _, ok := seen[key]; ok {
		return
	}
	seen[key] = struct{}{}
	*dst = append(*dst, f)
}

func sortFindings(findings []Finding) {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Kind != findings[j].Kind {
			return findings[i].Kind < findings[j].Kind
		}
		if findings[i].Session != findings[j].Session {
			return findings[i].Session < findings[j].Session
		}
		return findings[i].Detail < findings[j].Detail
	})
}

func findingLevel(kind string) Level {
	switch kind {
	case FindingLoginIDEqual, FindingSIDAdopted:
		return LevelHigh
	case FindingDomainWidened:
		return LevelHigh
	case FindingMissingSecure, FindingMissingHTTPOnly, FindingRotationMissing:
		return LevelMedium
	case FindingStaleSession:
		return LevelLow
	default:
		return LevelLow
	}
}

func levelRank(level Level) int {
	switch level {
	case LevelHigh:
		return 3
	case LevelMedium:
		return 2
	case LevelLow:
		return 1
	default:
		return 0
	}
}
