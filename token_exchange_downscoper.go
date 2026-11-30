package task

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// MaxExchangeDepth caps how deep a token exchange chain may go.
	MaxExchangeDepth = 3
	// MaxChildTTL caps the lifetime of an exchanged token.
	MaxChildTTL = 900 * time.Second
	// IdempotencyWindow is how long a request key keeps returning the same child.
	IdempotencyWindow = 10 * time.Minute
)

var (
	ErrInvalidRequest  = errors.New("invalid exchange request")
	ErrScopeEscalation = errors.New("scope escalation")
	ErrExchangeDepth   = errors.New("exchange depth exceeded")
	ErrUnknownToken    = errors.New("unknown token")
	ErrRevoked         = errors.New("token revoked")
	ErrTokenExpired    = errors.New("token expired")
	ErrStateRollback   = errors.New("state rollback rejected")
)

// ExchangeRequest describes one downscoped token request.
type ExchangeRequest struct {
	Scopes     []string
	TTL        time.Duration
	RequestKey string
}

// ExchangedToken is one token in an exchange chain.
type ExchangedToken struct {
	JTI       string
	ParentJTI string
	Subject   string
	Scopes    []string
	IssuedAt  time.Time
	ExpiresAt time.Time
	Depth     int
	State     string
}

// Claims is the verified view of a token.
type Claims struct {
	Subject   string
	JTI       string
	Scopes    []string
	ExpiresAt time.Time
	Depth     int
}

// ExchangeState is the portable form of all chains and revocations.
type ExchangeState struct {
	Tokens   []ExchangedToken
	Revoked  map[string]bool
	Requests map[string]string
}

// Downscoper issues and exchanges tokens that narrow their parent's rights.
type Downscoper struct {
	mu sync.Mutex

	clock func() time.Time

	tokens   map[string]ExchangedToken
	order    []string
	children map[string][]string
	revoked  map[string]bool
	requests map[string]string

	nextRoot  int
	nextChild int
}

// NewDownscoper builds an empty exchange ledger driven by clock.
func NewDownscoper(clock func() time.Time) *Downscoper {
	if clock == nil {
		clock = time.Now
	}
	return &Downscoper{
		clock:     clock,
		tokens:    make(map[string]ExchangedToken),
		children:  make(map[string][]string),
		revoked:   make(map[string]bool),
		requests:  make(map[string]string),
		nextRoot:  1,
		nextChild: 1,
	}
}

// Issue mints a root token for a subject.
func (d *Downscoper) Issue(subject string, scopes []string, ttl time.Duration) (ExchangedToken, error) {
	if subject == "" || len(scopes) == 0 || ttl <= 0 {
		return ExchangedToken{}, ErrInvalidRequest
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	now := d.clock()
	token := ExchangedToken{
		JTI:       d.allocateJTI("xt-r-", &d.nextRoot),
		Subject:   subject,
		Scopes:    cloneStrings(scopes),
		IssuedAt:  now,
		ExpiresAt: now.Add(ttl),
		Depth:     0,
		State:     "active",
	}
	d.tokens[token.JTI] = token
	d.order = append(d.order, token.JTI)
	return cloneToken(token), nil
}

// Exchange mints a child token whose rights are a subset of its parent.
func (d *Downscoper) Exchange(parent string, req ExchangeRequest) (ExchangedToken, error) {
	if req.RequestKey == "" || len(req.Scopes) == 0 || req.TTL <= 0 {
		return ExchangedToken{}, ErrInvalidRequest
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	now := d.clock()
	parentToken, ok := d.tokens[parent]
	if !ok {
		return ExchangedToken{}, ErrUnknownToken
	}
	if d.isRevokedLocked(parent) {
		return ExchangedToken{}, ErrRevoked
	}
	if !now.Before(parentToken.ExpiresAt) {
		return ExchangedToken{}, ErrTokenExpired
	}
	if parentToken.Depth >= MaxExchangeDepth {
		return ExchangedToken{}, ErrExchangeDepth
	}

	parentScopes := make(map[string]bool, len(parentToken.Scopes))
	for _, scope := range parentToken.Scopes {
		parentScopes[scope] = true
	}
	requestedScopes := make(map[string]bool, len(req.Scopes))
	for _, scope := range req.Scopes {
		if !parentScopes[scope] {
			return ExchangedToken{}, ErrScopeEscalation
		}
		requestedScopes[scope] = true
	}

	childScopes := make([]string, 0, len(requestedScopes))
	seen := make(map[string]bool, len(requestedScopes))
	for _, scope := range parentToken.Scopes {
		if requestedScopes[scope] && !seen[scope] {
			childScopes = append(childScopes, scope)
			seen[scope] = true
		}
	}

	remaining := parentToken.ExpiresAt.Sub(now)
	if remaining <= 0 {
		return ExchangedToken{}, ErrTokenExpired
	}
	ttl := req.TTL
	if ttl > remaining {
		ttl = remaining
	}
	if ttl > MaxChildTTL {
		ttl = MaxChildTTL
	}

	requestKey := idempotencyKey(parent, req.RequestKey)
	if childJTI, exists := d.requests[requestKey]; exists {
		if child, found := d.tokens[childJTI]; found {
			if !now.After(child.IssuedAt.Add(IdempotencyWindow)) {
				return cloneToken(child), nil
			}
		}
	}

	child := ExchangedToken{
		JTI:       d.allocateJTI("xt-c-", &d.nextChild),
		ParentJTI: parent,
		Subject:   parentToken.Subject,
		Scopes:    childScopes,
		IssuedAt:  now,
		ExpiresAt: now.Add(ttl),
		Depth:     parentToken.Depth + 1,
		State:     "active",
	}
	d.tokens[child.JTI] = child
	d.order = append(d.order, child.JTI)
	d.children[parent] = append(d.children[parent], child.JTI)
	d.requests[requestKey] = child.JTI
	return cloneToken(child), nil
}

// Verify checks a token and returns its claims.
func (d *Downscoper) Verify(child string) (Claims, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	token, ok := d.tokens[child]
	if !ok {
		return Claims{}, ErrUnknownToken
	}
	if d.isRevokedLocked(child) {
		return Claims{}, ErrRevoked
	}
	now := d.clock()
	if !now.Before(token.ExpiresAt) {
		return Claims{}, ErrTokenExpired
	}
	return Claims{
		Subject:   token.Subject,
		JTI:       token.JTI,
		Scopes:    cloneStrings(token.Scopes),
		ExpiresAt: token.ExpiresAt,
		Depth:     token.Depth,
	}, nil
}

// Revoke invalidates a token and every descendant, returning how many
// descendants were newly revoked.
func (d *Downscoper) Revoke(parentJTI string) int {
	d.mu.Lock()
	defer d.mu.Unlock()

	if _, ok := d.tokens[parentJTI]; !ok {
		return 0
	}
	if d.isRevokedLocked(parentJTI) {
		return 0
	}

	d.markRevokedLocked(parentJTI)
	newlyRevoked := 0
	queue := append([]string(nil), d.children[parentJTI]...)
	for len(queue) > 0 {
		child := queue[0]
		queue = queue[1:]
		if !d.isRevokedLocked(child) {
			d.markRevokedLocked(child)
			newlyRevoked++
		}
		queue = append(queue, d.children[child]...)
	}
	return newlyRevoked
}

// Descendants lists all descendants of a token in breadth-first order.
func (d *Downscoper) Descendants(jti string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()

	if _, ok := d.tokens[jti]; !ok {
		return []string{}
	}
	result := make([]string, 0)
	queue := append([]string(nil), d.children[jti]...)
	for len(queue) > 0 {
		child := queue[0]
		queue = queue[1:]
		result = append(result, child)
		queue = append(queue, d.children[child]...)
	}
	return result
}

// Depth reports the exchange depth of a token, or -1 when unknown.
func (d *Downscoper) Depth(jti string) int {
	d.mu.Lock()
	defer d.mu.Unlock()

	token, ok := d.tokens[jti]
	if !ok {
		return -1
	}
	return token.Depth
}

// Scopes returns the scopes carried by a token.
func (d *Downscoper) Scopes(jti string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	token, ok := d.tokens[jti]
	if !ok {
		return nil, ErrUnknownToken
	}
	return cloneStrings(token.Scopes), nil
}

// Status reports the lifecycle state of a token.
func (d *Downscoper) Status(jti string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	token, ok := d.tokens[jti]
	if !ok {
		return "", ErrUnknownToken
	}
	if d.isRevokedLocked(jti) {
		return "revoked", nil
	}
	if !d.clock().Before(token.ExpiresAt) {
		return "expired", nil
	}
	return "active", nil
}

// Snapshot captures the full exchange ledger.
func (d *Downscoper) Snapshot() (ExchangeState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	state := ExchangeState{
		Tokens:   make([]ExchangedToken, 0, len(d.order)),
		Revoked:  make(map[string]bool, len(d.revoked)),
		Requests: make(map[string]string, len(d.requests)),
	}
	for _, jti := range d.order {
		token, ok := d.tokens[jti]
		if !ok {
			continue
		}
		state.Tokens = append(state.Tokens, cloneToken(token))
	}
	for jti, revoked := range d.revoked {
		if revoked {
			state.Revoked[jti] = true
		}
	}
	for key, child := range d.requests {
		state.Requests[key] = child
	}
	return state, nil
}

// Restore replaces the ledger state with a previously captured snapshot.
func (d *Downscoper) Restore(state ExchangeState) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	tokens := make(map[string]ExchangedToken, len(state.Tokens))
	order := make([]string, 0, len(state.Tokens))
	for _, token := range state.Tokens {
		if token.JTI == "" {
			return ErrInvalidRequest
		}
		if _, exists := tokens[token.JTI]; exists {
			return ErrInvalidRequest
		}
		tokens[token.JTI] = cloneToken(token)
		order = append(order, token.JTI)
	}

	for _, jti := range order {
		token := tokens[jti]
		if token.Depth < 0 || token.Depth > MaxExchangeDepth {
			return ErrInvalidRequest
		}
		if !token.ExpiresAt.After(token.IssuedAt) {
			return ErrInvalidRequest
		}
		if token.ParentJTI == "" {
			if token.Depth != 0 {
				return ErrInvalidRequest
			}
			continue
		}
		parent, exists := tokens[token.ParentJTI]
		if !exists || token.Depth != parent.Depth+1 {
			return ErrInvalidRequest
		}
		if token.Subject != parent.Subject {
			return ErrInvalidRequest
		}
		if token.ExpiresAt.After(parent.ExpiresAt) {
			return ErrInvalidRequest
		}
		parentScopes := make(map[string]bool, len(parent.Scopes))
		for _, scope := range parent.Scopes {
			parentScopes[scope] = true
		}
		for _, scope := range token.Scopes {
			if !parentScopes[scope] {
				return ErrInvalidRequest
			}
		}
	}

	children := make(map[string][]string)
	for _, jti := range order {
		token := tokens[jti]
		if token.ParentJTI != "" {
			children[token.ParentJTI] = append(children[token.ParentJTI], jti)
		}
	}

	revoked := make(map[string]bool)
	for jti, isRevoked := range state.Revoked {
		if !isRevoked {
			continue
		}
		if _, exists := tokens[jti]; !exists {
			return ErrInvalidRequest
		}
		revoked[jti] = true
	}
	for jti, token := range tokens {
		if token.State == "revoked" {
			revoked[jti] = true
		}
	}

	queue := make([]string, 0, len(revoked))
	visited := make(map[string]bool, len(revoked))
	for _, jti := range order {
		if revoked[jti] {
			queue = append(queue, jti)
			visited[jti] = true
		}
	}
	for len(queue) > 0 {
		jti := queue[0]
		queue = queue[1:]
		for _, child := range children[jti] {
			revoked[child] = true
			if !visited[child] {
				visited[child] = true
				queue = append(queue, child)
			}
		}
	}
	for jti, token := range tokens {
		if revoked[jti] {
			token.State = "revoked"
			tokens[jti] = token
		}
	}

	requests := make(map[string]string, len(state.Requests))
	for key, childJTI := range state.Requests {
		if _, exists := tokens[childJTI]; !exists {
			return ErrInvalidRequest
		}
		requests[key] = childJTI
	}

	for jti := range d.revoked {
		if !revoked[jti] {
			return ErrStateRollback
		}
	}

	maxRoot := 0
	maxChild := 0
	for jti := range tokens {
		if n, ok := jtiCounter(jti, "xt-r-"); ok && n > maxRoot {
			maxRoot = n
		}
		if n, ok := jtiCounter(jti, "xt-c-"); ok && n > maxChild {
			maxChild = n
		}
	}

	d.tokens = tokens
	d.order = order
	d.children = children
	d.revoked = revoked
	d.requests = requests
	if next := maxRoot + 1; next > d.nextRoot {
		d.nextRoot = next
	}
	if next := maxChild + 1; next > d.nextChild {
		d.nextChild = next
	}
	return nil
}

func (d *Downscoper) allocateJTI(prefix string, counter *int) string {
	for {
		jti := fmt.Sprintf("%s%04d", prefix, *counter)
		(*counter)++
		if _, exists := d.tokens[jti]; !exists {
			return jti
		}
	}
}

func (d *Downscoper) isRevokedLocked(jti string) bool {
	if d.revoked[jti] {
		return true
	}
	token, ok := d.tokens[jti]
	return ok && token.State == "revoked"
}

func (d *Downscoper) markRevokedLocked(jti string) {
	d.revoked[jti] = true
	token := d.tokens[jti]
	token.State = "revoked"
	d.tokens[jti] = token
}

func idempotencyKey(parentJTI, requestKey string) string {
	return parentJTI + "\x00" + requestKey
}

func jtiCounter(jti, prefix string) (int, bool) {
	if !strings.HasPrefix(jti, prefix) {
		return 0, false
	}
	value, err := strconv.Atoi(strings.TrimPrefix(jti, prefix))
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

func cloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	cloned := make([]string, len(values))
	copy(cloned, values)
	return cloned
}

func cloneToken(token ExchangedToken) ExchangedToken {
	token.Scopes = cloneStrings(token.Scopes)
	return token
}
