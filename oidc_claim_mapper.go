package task

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"time"
)

const (
	// MaxAttrValues caps how many values one identity attribute may carry.
	MaxAttrValues = 16
)

var (
	ErrNoActiveMapping      = errors.New("no active mapping version")
	ErrVersionNotFound      = errors.New("mapping version not found")
	ErrRequiredClaimMissing = errors.New("required claim missing")
	ErrClaimConflict        = errors.New("claim conflict")
	ErrInvalidRule          = errors.New("invalid rule")
	ErrStateRollback        = errors.New("state rollback rejected")
)

// ClaimRule maps one claim condition onto a local role or attribute.
type ClaimRule struct {
	ID        string
	ClaimPath string
	Op        string
	Match     []string
	Target    string
	Value     string
	Effect    string
}

// Identity is the local identity produced from one claim set.
type Identity struct {
	Subject string
	Roles   []string
	Attrs   map[string][]string
}

// MapperState is the portable form of all versions and session pins.
type MapperState struct {
	ActiveVersion int
	StagedVersion int
	Versions      map[int][]ClaimRule
	Pins          map[string]int
}

// ClaimMapper evaluates versioned claim rules and pins sessions to a version.
type ClaimMapper struct {
	clock func() time.Time

	mu            sync.RWMutex
	nextVersion   int
	activeVersion int
	rules         map[int][]ClaimRule
	pins          map[string]int
}

// NewClaimMapper builds an empty mapper driven by clock.
func NewClaimMapper(clock func() time.Time) *ClaimMapper {
	return &ClaimMapper{
		clock: clock,
		rules: make(map[int][]ClaimRule),
		pins:  make(map[string]int),
	}
}

// Apply evaluates the active rule set against one claim set.
func (m *ClaimMapper) Apply(claims map[string]any) (Identity, error) {
	m.mu.RLock()
	version := m.activeVersion
	m.mu.RUnlock()
	if version == 0 {
		return Identity{}, ErrNoActiveMapping
	}
	return m.evaluate(version, claims)
}

// Stage validates a rule set and stores it as the next version.
func (m *ClaimMapper) Stage(rules []ClaimRule) (int, error) {
	for _, rule := range rules {
		if err := validateRule(rule); err != nil {
			return 0, err
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.nextVersion++
	version := m.nextVersion
	archived := make([]ClaimRule, len(rules))
	copy(archived, rules)
	m.rules[version] = archived
	return version, nil
}

// Activate makes a staged version the active one.
func (m *ClaimMapper) Activate(version int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rules[version]; !ok {
		return ErrVersionNotFound
	}
	m.activeVersion = version
	return nil
}

// MapForSession evaluates claims with the version pinned to a session.
func (m *ClaimMapper) MapForSession(sessionID string, claims map[string]any) (Identity, error) {
	m.mu.RLock()
	version, pinned := m.pins[sessionID]
	active := m.activeVersion
	m.mu.RUnlock()

	if !pinned {
		if active == 0 {
			return Identity{}, ErrNoActiveMapping
		}
		m.mu.Lock()
		if existing, ok := m.pins[sessionID]; ok {
			version = existing
		} else {
			version = active
			m.pins[sessionID] = active
		}
		m.mu.Unlock()
	}
	return m.evaluate(version, claims)
}

// Pin fixes a session to the currently active mapping version.
func (m *ClaimMapper) Pin(sessionID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if version, ok := m.pins[sessionID]; ok {
		return version
	}
	if m.activeVersion == 0 {
		return 0
	}
	m.pins[sessionID] = m.activeVersion
	return m.activeVersion
}

// Snapshot captures the full mapper state.
func (m *ClaimMapper) Snapshot() (MapperState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	state := MapperState{
		ActiveVersion: m.activeVersion,
		StagedVersion: m.nextVersion,
		Versions:      make(map[int][]ClaimRule, len(m.rules)),
		Pins:          make(map[string]int, len(m.pins)),
	}
	for version, rules := range m.rules {
		archived := make([]ClaimRule, len(rules))
		copy(archived, rules)
		state.Versions[version] = archived
	}
	for sessionID, version := range m.pins {
		state.Pins[sessionID] = version
	}
	return state, nil
}

// Restore replaces the mapper state with a previously captured snapshot.
func (m *ClaimMapper) Restore(state MapperState) error {
	if state.ActiveVersion != 0 {
		if _, ok := state.Versions[state.ActiveVersion]; !ok {
			return ErrVersionNotFound
		}
	}
	for _, version := range state.Pins {
		if _, ok := state.Versions[version]; !ok {
			return ErrVersionNotFound
		}
	}

	rules := make(map[int][]ClaimRule, len(state.Versions))
	nextVersion := state.StagedVersion
	for version, archived := range state.Versions {
		copied := make([]ClaimRule, len(archived))
		copy(copied, archived)
		rules[version] = copied
		if version > nextVersion {
			nextVersion = version
		}
	}
	pins := make(map[string]int, len(state.Pins))
	for sessionID, version := range state.Pins {
		pins[sessionID] = version
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.activeVersion = state.ActiveVersion
	m.nextVersion = nextVersion
	m.rules = rules
	m.pins = pins
	return nil
}

// Version reports the active mapping version.
func (m *ClaimMapper) Version() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeVersion
}

// Rules returns the stored rule set of one version.
func (m *ClaimMapper) Rules(version int) ([]ClaimRule, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	archived, ok := m.rules[version]
	if !ok {
		return nil, ErrVersionNotFound
	}
	copied := make([]ClaimRule, len(archived))
	copy(copied, archived)
	return copied, nil
}

func validateRule(rule ClaimRule) error {
	switch rule.Op {
	case "eq", "oneOf", "contains", "required":
	default:
		return ErrInvalidRule
	}
	switch rule.Effect {
	case "allow", "deny":
	default:
		return ErrInvalidRule
	}
	if rule.ClaimPath == "" {
		return ErrInvalidRule
	}
	if rule.Op != "required" && rule.Target == "" {
		return ErrInvalidRule
	}
	return nil
}

func (m *ClaimMapper) evaluate(version int, claims map[string]any) (Identity, error) {
	m.mu.RLock()
	archived, ok := m.rules[version]
	rules := make([]ClaimRule, len(archived))
	copy(rules, archived)
	m.mu.RUnlock()
	if !ok {
		return Identity{}, ErrVersionNotFound
	}

	identity := Identity{}
	if value, ok := claims["sub"]; ok {
		identity.Subject = toClaimString(value)
	}

	for _, rule := range rules {
		if rule.Op != "required" {
			continue
		}
		value, ok := resolveClaim(claims, rule.ClaimPath)
		if !ok || isEmptyValue(value) {
			return Identity{}, ErrRequiredClaimMissing
		}
	}

	allowValues := make(map[string][]string)
	denyTargets := make(map[string]bool)

	for _, rule := range rules {
		if rule.Op == "required" {
			continue
		}

		value, ok := resolveClaim(claims, rule.ClaimPath)
		if !ok {
			continue
		}

		matched := false
		switch rule.Op {
		case "eq", "oneOf":
			if isScalar(value) && matchAny(toClaimString(value), rule.Match) {
				matched = true
			}
		case "contains":
			for _, element := range sliceElements(value) {
				text := toClaimString(element)
				if matchAny(text, rule.Match) {
					matched = true
					if rule.Effect == "allow" {
						allowValues[rule.Target] = append(allowValues[rule.Target], text)
					}
				}
			}
		}

		if !matched {
			continue
		}
		if rule.Effect == "deny" {
			denyTargets[rule.Target] = true
		} else if rule.Op != "contains" {
			allowValues[rule.Target] = append(allowValues[rule.Target], rule.Value)
		}
	}

	for target := range allowValues {
		if denyTargets[target] {
			return Identity{}, ErrClaimConflict
		}
	}

	for target, values := range allowValues {
		folded := foldValues(values)
		if len(folded) == 0 {
			continue
		}
		if target == "role" {
			identity.Roles = folded
		} else {
			if identity.Attrs == nil {
				identity.Attrs = make(map[string][]string)
			}
			identity.Attrs[target] = folded
		}
	}
	return identity, nil
}

func foldValues(values []string) []string {
	seen := make(map[string]bool, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		unique = append(unique, value)
	}
	sort.Strings(unique)
	if len(unique) > MaxAttrValues {
		unique = unique[:MaxAttrValues]
	}
	return unique
}

func resolveClaim(claims map[string]any, path string) (any, bool) {
	var current any = claims
	for _, segment := range splitPath(path) {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[segment]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func splitPath(path string) []string {
	segments := []string{}
	start := 0
	for i := 0; i < len(path); i++ {
		if path[i] == '.' {
			segments = append(segments, path[start:i])
			start = i + 1
		}
	}
	return append(segments, path[start:])
}

func matchAny(value string, candidates []string) bool {
	for _, candidate := range candidates {
		if value == candidate {
			return true
		}
	}
	return false
}

func toClaimString(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func isScalar(value any) bool {
	if value == nil {
		return false
	}
	kind := reflect.TypeOf(value).Kind()
	return kind != reflect.Array && kind != reflect.Slice &&
		kind != reflect.Map && kind != reflect.Struct
}

func isEmptyValue(value any) bool {
	if value == nil {
		return true
	}
	if text, ok := value.(string); ok {
		return text == ""
	}
	kind := reflect.TypeOf(value).Kind()
	if kind == reflect.Slice || kind == reflect.Array ||
		kind == reflect.Map || kind == reflect.Chan {
		return reflect.ValueOf(value).Len() == 0
	}
	if kind == reflect.Ptr || kind == reflect.Interface {
		return reflect.ValueOf(value).IsNil()
	}
	return false
}

func sliceElements(value any) []any {
	reflected := reflect.ValueOf(value)
	if reflected.Kind() != reflect.Slice && reflected.Kind() != reflect.Array {
		return nil
	}
	elements := make([]any, reflected.Len())
	for i := 0; i < reflected.Len(); i++ {
		elements[i] = reflected.Index(i).Interface()
	}
	return elements
}
