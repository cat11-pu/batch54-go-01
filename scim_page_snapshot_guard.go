package task

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidInput     = errors.New("invalid input")
	ErrHandleNotFound   = errors.New("page handle not found")
	ErrHandleExpired    = errors.New("page snapshot expired")
	ErrInvalidIndex     = errors.New("invalid start index")
	ErrInvalidCount     = errors.New("invalid count")
	ErrTooManySnapshots = errors.New("tenant snapshot limit reached")
	ErrSnapshotTooLarge = errors.New("snapshot id limit exceeded")
	ErrInvalidFilter    = errors.New("invalid filter")
	ErrInvalidSort      = errors.New("invalid sortBy")
	ErrResourceNotFound = errors.New("resource not found")
)

// 快照链状态机的取值。
const (
	HandleStateOpen       = "open"
	HandleStatePaginating = "paginating"
	HandleStateExpired    = "expired"
	HandleStateReleased   = "released"
)

const (
	maxTenantSnapshots = 5
	maxSnapshotIDs     = 10000
	maxPageSize        = 100
	snapshotIdleLimit  = 600 * time.Second
)

// Resource 是一条被分页的目录资源。
type Resource struct {
	ID          string
	UserName    string
	DisplayName string
	Version     int
}

// PageHandle 是一条快照链的句柄。
type PageHandle struct {
	ID         string
	Tenant     string
	State      string
	Total      int
	Generation int
}

// ResultPage 是一页查询结果。
type ResultPage struct {
	Handle       string
	StartIndex   int
	ItemsPerPage int
	TotalResults int
	Resources    []Resource
}

// PageState 是快照链与资源集合的完整可持久化视图。
type PageState struct {
	Handles    []PageHandle
	Orders     map[string][]string
	Filters    map[string]string
	Sorts      map[string]string
	LastAccess map[string]time.Time
	Live       map[string][]Resource
	NextSeq    int
	NextGen    int
}

type snapshotChain struct {
	handle     PageHandle
	filter     string
	sortBy     string
	order      []string
	frozen     bool
	lastAccess time.Time
}

// PageSnapshotGuard 负责列表分页快照、租户配额与资源集合。
type PageSnapshotGuard struct {
	mu      sync.Mutex
	clock   func() time.Time
	seq     int
	gen     int
	handles map[string]*snapshotChain
	live    map[string]map[string]*Resource
}

// NewPageSnapshotGuard 创建分页快照管理器，clock 为 nil 时使用系统时钟。
func NewPageSnapshotGuard(clock func() time.Time) *PageSnapshotGuard {
	if clock == nil {
		clock = time.Now
	}
	return &PageSnapshotGuard{
		clock:   clock,
		seq:     1,
		gen:     1,
		handles: make(map[string]*snapshotChain),
		live:    make(map[string]map[string]*Resource),
	}
}

// Put 写入或更新一条资源。
func (g *PageSnapshotGuard) Put(tenant string, res Resource) error {
	if tenant == "" || res.ID == "" {
		return ErrInvalidInput
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	resources := g.live[tenant]
	if resources == nil {
		resources = make(map[string]*Resource)
		g.live[tenant] = resources
	}
	copied := res
	resources[res.ID] = &copied
	return nil
}

// Delete 从租户资源集合中删除一条资源。
func (g *PageSnapshotGuard) Delete(tenant, id string) error {
	if tenant == "" || id == "" {
		return ErrInvalidInput
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	resources := g.live[tenant]
	if resources == nil {
		return ErrResourceNotFound
	}
	if _, ok := resources[id]; !ok {
		return ErrResourceNotFound
	}
	delete(resources, id)
	return nil
}

// Count 返回租户当前资源数。
func (g *PageSnapshotGuard) Count(tenant string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.live[tenant])
}

// Query 创建一条新的快照链并返回句柄。
func (g *PageSnapshotGuard) Query(tenant, filter, sortBy string) (PageHandle, error) {
	if tenant == "" {
		return PageHandle{}, ErrInvalidInput
	}
	if _, err := parseFilter(filter); err != nil {
		return PageHandle{}, err
	}
	if _, _, err := parseSort(sortBy); err != nil {
		return PageHandle{}, err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.clock()
	if len(g.live[tenant]) > maxSnapshotIDs {
		return PageHandle{}, ErrSnapshotTooLarge
	}
	if g.activeSnapshotsLocked(tenant, now) >= maxTenantSnapshots {
		return PageHandle{}, ErrTooManySnapshots
	}

	handle := PageHandle{
		ID:         g.nextHandleIDLocked(),
		Tenant:     tenant,
		State:      HandleStateOpen,
		Generation: g.nextGenerationLocked(),
	}
	g.handles[handle.ID] = &snapshotChain{
		handle:     handle,
		filter:     filter,
		sortBy:     sortBy,
		lastAccess: now,
	}
	return handle, nil
}

// Page 在快照链上切出一页。
func (g *PageSnapshotGuard) Page(handle string, startIndex, count int) (ResultPage, error) {
	if startIndex < 1 {
		return ResultPage{}, ErrInvalidIndex
	}
	if count < 1 {
		return ResultPage{}, ErrInvalidCount
	}
	if count > maxPageSize {
		count = maxPageSize
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	chain, ok := g.handles[handle]
	if !ok {
		return ResultPage{}, ErrHandleNotFound
	}
	if chain.handle.State == HandleStateReleased {
		return ResultPage{}, ErrHandleNotFound
	}
	now := g.clock()
	if g.expiredLocked(chain, now) {
		return ResultPage{}, ErrHandleExpired
	}

	if !chain.frozen {
		resources := g.live[chain.handle.Tenant]
		if len(resources) > maxSnapshotIDs {
			return ResultPage{}, ErrSnapshotTooLarge
		}
		filter, err := parseFilter(chain.filter)
		if err != nil {
			return ResultPage{}, err
		}
		key, descending, err := parseSort(chain.sortBy)
		if err != nil {
			return ResultPage{}, err
		}
		chain.order = orderedIDs(resources, filter, key, descending)
		chain.frozen = true
		chain.handle.State = HandleStatePaginating
	}

	chain.lastAccess = now
	total := len(chain.order)
	result := ResultPage{
		Handle:       chain.handle.ID,
		StartIndex:   startIndex,
		ItemsPerPage: count,
		TotalResults: total,
		Resources:    make([]Resource, 0, count),
	}

	offset := startIndex - 1
	if offset >= total {
		return result, nil
	}
	end := offset + count
	if end > total {
		end = total
	}

	resources := g.live[chain.handle.Tenant]
	for _, id := range chain.order[offset:end] {
		if resource, exists := resources[id]; exists {
			result.Resources = append(result.Resources, *resource)
		}
	}
	return result, nil
}

// Refresh 基于当前资源集合新建一条快照链并释放旧链。
func (g *PageSnapshotGuard) Refresh(handle string) (PageHandle, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	old, ok := g.handles[handle]
	if !ok {
		return PageHandle{}, ErrHandleNotFound
	}
	if old.handle.State == HandleStateReleased {
		return PageHandle{}, ErrHandleNotFound
	}
	now := g.clock()
	if g.expiredLocked(old, now) {
		return PageHandle{}, ErrHandleExpired
	}

	tenant := old.handle.Tenant
	if len(g.live[tenant]) > maxSnapshotIDs {
		return PageHandle{}, ErrSnapshotTooLarge
	}

	next := PageHandle{
		ID:         g.nextHandleIDLocked(),
		Tenant:     tenant,
		State:      HandleStateOpen,
		Generation: g.nextGenerationLocked(),
	}
	delete(g.handles, handle)
	g.handles[next.ID] = &snapshotChain{
		handle:     next,
		filter:     old.filter,
		sortBy:     old.sortBy,
		lastAccess: now,
	}
	return next, nil
}

// Release 释放一条快照链。
func (g *PageSnapshotGuard) Release(handle string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.handles[handle]; !ok {
		return ErrHandleNotFound
	}
	delete(g.handles, handle)
	return nil
}

// ActiveSnapshots 返回租户的活跃快照链数量。
func (g *PageSnapshotGuard) ActiveSnapshots(tenant string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.activeSnapshotsLocked(tenant, g.clock())
}

// Snapshot 导出快照链与资源集合。
func (g *PageSnapshotGuard) Snapshot() (PageState, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	handles := make([]PageHandle, 0, len(g.handles))
	for _, chain := range g.handles {
		handles = append(handles, chain.handle)
	}
	sort.Slice(handles, func(i, j int) bool {
		return handles[i].ID < handles[j].ID
	})

	state := PageState{
		Handles:    handles,
		Orders:     make(map[string][]string),
		Filters:    make(map[string]string),
		Sorts:      make(map[string]string),
		LastAccess: make(map[string]time.Time),
		Live:       make(map[string][]Resource),
		NextSeq:    g.seq,
		NextGen:    g.gen,
	}
	for _, chain := range g.handles {
		id := chain.handle.ID
		if chain.frozen {
			state.Orders[id] = append([]string{}, chain.order...)
		}
		state.Filters[id] = chain.filter
		state.Sorts[id] = chain.sortBy
		state.LastAccess[id] = chain.lastAccess
	}
	for tenant, resources := range g.live {
		rows := make([]Resource, 0, len(resources))
		for _, resource := range resources {
			rows = append(rows, *resource)
		}
		sort.Slice(rows, func(i, j int) bool {
			return rows[i].ID < rows[j].ID
		})
		state.Live[tenant] = rows
	}
	return state, nil
}

// Restore 用给定视图覆盖内部状态。
func (g *PageSnapshotGuard) Restore(state PageState) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	handles := make(map[string]*snapshotChain, len(state.Handles))
	for _, handle := range state.Handles {
		if handle.ID == "" {
			continue
		}
		chain := &snapshotChain{
			handle:     handle,
			filter:     state.Filters[handle.ID],
			sortBy:     state.Sorts[handle.ID],
			lastAccess: state.LastAccess[handle.ID],
		}
		if order, ok := state.Orders[handle.ID]; ok {
			chain.order = append([]string{}, order...)
			chain.frozen = true
		}
		handles[handle.ID] = chain
	}

	live := make(map[string]map[string]*Resource, len(state.Live))
	for tenant, rows := range state.Live {
		resources := make(map[string]*Resource, len(rows))
		for i := range rows {
			copied := rows[i]
			resources[copied.ID] = &copied
		}
		live[tenant] = resources
	}

	g.handles = handles
	g.live = live
	g.seq = state.NextSeq
	if g.seq < 1 {
		g.seq = 1
	}
	g.gen = state.NextGen
	if g.gen < 1 {
		g.gen = 1
	}
	return nil
}

type filterSpec struct {
	prefix string
	active bool
}

func parseFilter(filter string) (filterSpec, error) {
	text := strings.TrimSpace(filter)
	if text == "" {
		return filterSpec{}, nil
	}

	const attribute = "userName"
	if !strings.HasPrefix(text, attribute) {
		return filterSpec{}, ErrInvalidFilter
	}
	rest := text[len(attribute):]
	if rest == "" || !isFilterSpace(rest[0]) {
		return filterSpec{}, ErrInvalidFilter
	}
	rest = strings.TrimLeft(rest, " \t\r\n")
	if !strings.HasPrefix(rest, "sw") {
		return filterSpec{}, ErrInvalidFilter
	}
	rest = rest[len("sw"):]
	if rest == "" || !isFilterSpace(rest[0]) {
		return filterSpec{}, ErrInvalidFilter
	}
	rest = strings.TrimLeft(rest, " \t\r\n")
	if len(rest) < 2 || rest[0] != '"' || rest[len(rest)-1] != '"' {
		return filterSpec{}, ErrInvalidFilter
	}
	prefix, err := strconv.Unquote(rest)
	if err != nil {
		return filterSpec{}, ErrInvalidFilter
	}
	return filterSpec{prefix: prefix, active: true}, nil
}

func isFilterSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

func parseSort(sortBy string) (string, bool, error) {
	switch sortBy {
	case "":
		return "id", false, nil
	case "userName":
		return "userName", false, nil
	case "-userName":
		return "userName", true, nil
	case "displayName":
		return "displayName", false, nil
	case "-displayName":
		return "displayName", true, nil
	default:
		return "", false, ErrInvalidSort
	}
}

func orderedIDs(resources map[string]*Resource, filter filterSpec, key string, descending bool) []string {
	ids := make([]string, 0, len(resources))
	for id, resource := range resources {
		if filter.active && !strings.HasPrefix(resource.UserName, filter.prefix) {
			continue
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left := resources[ids[i]]
		right := resources[ids[j]]
		leftValue := sortValue(left, key)
		rightValue := sortValue(right, key)
		if leftValue != rightValue {
			if descending {
				return leftValue > rightValue
			}
			return leftValue < rightValue
		}
		return left.ID < right.ID
	})
	return ids
}

func sortValue(resource *Resource, key string) string {
	switch key {
	case "userName":
		return resource.UserName
	case "displayName":
		return resource.DisplayName
	default:
		return resource.ID
	}
}

func (g *PageSnapshotGuard) expiredLocked(chain *snapshotChain, now time.Time) bool {
	if chain.handle.State == HandleStateReleased {
		return false
	}
	if chain.handle.State == HandleStateExpired {
		return true
	}
	if now.Sub(chain.lastAccess) > snapshotIdleLimit {
		chain.handle.State = HandleStateExpired
		return true
	}
	return false
}

func (g *PageSnapshotGuard) activeSnapshotsLocked(tenant string, now time.Time) int {
	active := 0
	for _, chain := range g.handles {
		if chain.handle.Tenant != tenant {
			continue
		}
		if g.expiredLocked(chain, now) {
			continue
		}
		if chain.handle.State == HandleStateOpen || chain.handle.State == HandleStatePaginating {
			active++
		}
	}
	return active
}

func (g *PageSnapshotGuard) nextHandleIDLocked() string {
	for {
		id := "ph-" + strconv.Itoa(g.seq)
		g.seq++
		if _, exists := g.handles[id]; !exists {
			return id
		}
	}
}

func (g *PageSnapshotGuard) nextGenerationLocked() int {
	generation := g.gen
	g.gen++
	return generation
}
