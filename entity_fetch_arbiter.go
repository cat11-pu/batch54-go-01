package task

import (
	"errors"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
)

var (
	ErrMalformedDocument = errors.New("malformed document")
	ErrHostNotAllowed    = errors.New("host not allowed")
	ErrBudgetTooHigh     = errors.New("budget too high")
	ErrBudgetExceeded    = errors.New("budget exceeded")
	ErrInvalidHost       = errors.New("invalid host")
	ErrInvalidKind       = errors.New("invalid kind")
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrDocumentLimit     = errors.New("document limit")
)

// EntityKind classifies an entity declaration.
type EntityKind int

const (
	EntityInternal EntityKind = iota
	EntityExternal
	EntityParameter
)

// EntityFetch is the arbitration outcome for one entity request.
type EntityFetch struct {
	DocID    string
	SystemID string
	Host     string
	Path     string
	Allowed  bool
	Reason   string
}

// OOBAttempt is one out of band callback attempted by a document.
type OOBAttempt struct {
	Host     string
	Protocol string
}

// FetchReport aggregates the fetch activity of one document.
type FetchReport struct {
	DocID       string
	Fetches     int
	Bytes       int
	Blocked     int
	OOBAttempts int
	OOBHosts    []string
}

// ArbiterConfig bounds the arbiter.
type ArbiterConfig struct {
	MaxFetchesPerDoc int
	MaxBytesPerDoc   int
	MaxDocuments     int
}

// Arbiter sits between a streaming parser and the entity resolver.
type Arbiter struct {
	mu    sync.Mutex
	cfg   ArbiterConfig
	hosts map[string]hostPolicy
	docs  map[string]*documentState
}

type hostPolicy struct {
	paths map[string]struct{}
}

type documentState struct {
	fetchBudget int
	byteBudget  int
	fetches     int
	bytes       int
	blocked     int
	oobAttempts int
	oobHosts    map[string]struct{}
}

// NewArbiter returns an arbiter using cfg.
func NewArbiter(cfg ArbiterConfig) *Arbiter {
	if cfg.MaxFetchesPerDoc <= 0 || cfg.MaxFetchesPerDoc > 4 {
		cfg.MaxFetchesPerDoc = 4
	}
	if cfg.MaxBytesPerDoc <= 0 || cfg.MaxBytesPerDoc > 8192 {
		cfg.MaxBytesPerDoc = 8192
	}
	if cfg.MaxDocuments < 0 {
		cfg.MaxDocuments = 0
	}
	return &Arbiter{
		cfg:   cfg,
		hosts: make(map[string]hostPolicy),
		docs:  make(map[string]*documentState),
	}
}

// Request arbitrates one external entity reference.
func (a *Arbiter) Request(docID, systemID string, kind EntityKind) (EntityFetch, error) {
	fetch := EntityFetch{DocID: docID, SystemID: systemID}

	switch kind {
	case EntityInternal, EntityExternal, EntityParameter:
	default:
		return fetch, ErrInvalidKind
	}

	u, err := url.Parse(systemID)
	if err != nil || u.Scheme == "" {
		return fetch, ErrMalformedDocument
	}

	fetch.Host = u.Hostname()
	fetch.Path = normalizePath(u.Path)

	a.mu.Lock()
	defer a.mu.Unlock()

	doc, err := a.documentLocked(docID)
	if err != nil {
		return fetch, err
	}

	if u.Scheme != "https" {
		doc.blocked++
		fetch.Reason = "scheme"
		return fetch, nil
	}
	if u.Opaque != "" || u.Host == "" || fetch.Host == "" {
		return fetch, ErrMalformedDocument
	}

	policy, ok := a.hosts[fetch.Host]
	if !ok {
		doc.blocked++
		fetch.Reason = "host"
		return fetch, nil
	}
	if !matchesAnyPath(fetch.Path, policy.paths) {
		doc.blocked++
		fetch.Reason = "path"
		return fetch, nil
	}
	if doc.fetches >= doc.fetchBudget {
		doc.blocked++
		fetch.Reason = "budget"
		return fetch, nil
	}
	if doc.bytes >= doc.byteBudget {
		doc.blocked++
		fetch.Reason = "bytes"
		return fetch, nil
	}

	doc.fetches++
	fetch.Allowed = true
	return fetch, nil
}

// AllowHost adds host to the allowlist with its path prefixes.
func (a *Arbiter) AllowHost(host string, paths []string) error {
	if !validHost(host) {
		return ErrInvalidHost
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	policy, ok := a.hosts[host]
	if !ok {
		policy.paths = make(map[string]struct{})
	}
	for _, prefix := range paths {
		if prefix == "" {
			continue
		}
		policy.paths[prefix] = struct{}{}
	}
	a.hosts[host] = policy
	return nil
}

// RevokeHost removes host from the allowlist.
func (a *Arbiter) RevokeHost(host string) error {
	if !validHost(host) {
		return ErrInvalidHost
	}

	a.mu.Lock()
	delete(a.hosts, host)
	a.mu.Unlock()
	return nil
}

// Allowed reports whether host is currently allowlisted.
func (a *Arbiter) Allowed(host string) bool {
	a.mu.Lock()
	_, ok := a.hosts[host]
	a.mu.Unlock()
	return ok
}

// SetBudget opens the fetch and byte budget of docID.
func (a *Arbiter) SetBudget(docID string, fetches, bytes int) error {
	if fetches < 0 || bytes < 0 {
		return ErrInvalidArgument
	}
	if fetches > a.cfg.MaxFetchesPerDoc || bytes > a.cfg.MaxBytesPerDoc {
		return ErrBudgetTooHigh
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	doc, err := a.documentLocked(docID)
	if err != nil {
		return err
	}
	doc.fetchBudget = fetches
	doc.byteBudget = bytes
	return nil
}

// Budget returns the budget of docID.
func (a *Arbiter) Budget(docID string) (int, int, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	doc, ok := a.docs[docID]
	if !ok {
		return 0, 0, false
	}
	return doc.fetchBudget, doc.byteBudget, true
}

// RecordBytes accounts bytes read for docID.
func (a *Arbiter) RecordBytes(docID string, n int) error {
	if n < 0 {
		return ErrInvalidArgument
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	doc, err := a.documentLocked(docID)
	if err != nil {
		return err
	}
	if doc.bytes > doc.byteBudget || n > doc.byteBudget-doc.bytes {
		return ErrBudgetExceeded
	}
	doc.bytes += n
	return nil
}

// RecordOOB records an out of band callback attempt.
func (a *Arbiter) RecordOOB(docID string, attempt OOBAttempt) {
	a.mu.Lock()
	defer a.mu.Unlock()

	doc, err := a.documentLocked(docID)
	if err != nil {
		return
	}
	doc.oobAttempts++
	doc.oobHosts[attempt.Host] = struct{}{}
}

// SanitizeError maps an internal error to the externally visible one.
func (a *Arbiter) SanitizeError(err error) error {
	if err == nil {
		return nil
	}
	return ErrMalformedDocument
}

// Report returns the fetch report of docID.
func (a *Arbiter) Report(docID string) FetchReport {
	a.mu.Lock()
	defer a.mu.Unlock()

	report := FetchReport{DocID: docID}
	doc, ok := a.docs[docID]
	if !ok {
		return report
	}

	report.Fetches = doc.fetches
	report.Bytes = doc.bytes
	report.Blocked = doc.blocked
	report.OOBAttempts = doc.oobAttempts
	if len(doc.oobHosts) > 0 {
		report.OOBHosts = make([]string, 0, len(doc.oobHosts))
		for host := range doc.oobHosts {
			report.OOBHosts = append(report.OOBHosts, host)
		}
		sort.Strings(report.OOBHosts)
	}
	return report
}

// ResetDocument clears the budget and counters of docID.
func (a *Arbiter) ResetDocument(docID string) error {
	a.mu.Lock()
	delete(a.docs, docID)
	a.mu.Unlock()
	return nil
}

func (a *Arbiter) documentLocked(docID string) (*documentState, error) {
	if doc, ok := a.docs[docID]; ok {
		return doc, nil
	}
	if a.cfg.MaxDocuments > 0 && len(a.docs) >= a.cfg.MaxDocuments {
		return nil, ErrDocumentLimit
	}
	doc := &documentState{oobHosts: make(map[string]struct{})}
	a.docs[docID] = doc
	return doc, nil
}

func normalizePath(p string) string {
	if p == "" {
		return "/"
	}
	return path.Clean(p)
}

func matchesAnyPath(requestPath string, prefixes map[string]struct{}) bool {
	for prefix := range prefixes {
		if pathPrefixMatches(requestPath, prefix) {
			return true
		}
	}
	return false
}

func pathPrefixMatches(requestPath, prefix string) bool {
	if prefix == "" {
		return false
	}
	normalizedPrefix := path.Clean(prefix)
	if normalizedPrefix == "." {
		return false
	}
	if normalizedPrefix == "/" {
		return true
	}
	if requestPath == normalizedPrefix {
		return true
	}
	if !strings.HasPrefix(requestPath, normalizedPrefix) {
		return false
	}
	if strings.HasSuffix(prefix, "/") {
		return len(requestPath) > len(normalizedPrefix) &&
			requestPath[len(normalizedPrefix)] == '/'
	}
	return true
}

func validHost(host string) bool {
	if host == "" || strings.TrimSpace(host) != host || strings.HasSuffix(host, ".") {
		return false
	}
	if strings.ContainsAny(host, "/\\:@?#[]%") {
		return false
	}
	for _, r := range host {
		if r > 127 || (r >= 'A' && r <= 'Z') {
			return false
		}
		if !(r >= 'a' && r <= 'z') &&
			!(r >= '0' && r <= '9') &&
			r != '.' && r != '-' && r != '_' {
			return false
		}
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
	}
	return true
}
