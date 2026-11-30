package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrDuplicateParam     = errors.New("duplicate param")
	ErrSourceConflict     = errors.New("source conflict")
	ErrTooManyOccurrences = errors.New("too many occurrences")
	ErrArrayTooLong       = errors.New("array too long")
	ErrInvalidSpec        = errors.New("invalid spec")
	ErrNoSuchKey          = errors.New("no such key")
	ErrMalformedParts     = errors.New("malformed parts")
)

// Source identifies where a parameter occurrence came from.
type Source int

const (
	SourceQuery Source = iota
	SourceForm
	SourceCookie
	SourceHeader
)

// Parts holds the raw request material of the four sources.
type Parts struct {
	Query  string
	Body   string
	Header map[string][]string
	Cookie map[string][]string
}

// Spec declares how one parameter key must be resolved.
type Spec struct {
	Key       string
	Sources   []Source
	Protected bool
	Array     bool
}

// ParamSpecs is the declared spec list of a request.
type ParamSpecs []Spec

// Occurrence is one raw appearance of a parameter key.
type Occurrence struct {
	Key    string
	Source Source
	Index  int
	Value  string
}

// Trace explains how a key was resolved.
type Trace struct {
	Key    string
	Source Source
	Values []string
	Rank   int
	Folded bool
}

// ParamView is the resolved, read only parameter view of one request.
type ParamView struct {
	keys []string
}

// CasePolicy selects key case handling.
type CasePolicy int

const (
	CaseSensitive CasePolicy = iota
	CaseFoldLower
)

// Option configures a Resolver.
type Option func(*resolverOptions)

type resolverOptions struct {
	order      []Source
	arrayLimit int
	casePolicy CasePolicy
}

// Resolver resolves request parts into a ParamView.
type Resolver struct {
	opts resolverOptions
}

// NewResolver returns a resolver configured by opts.
func NewResolver(opts ...Option) *Resolver {
	return &Resolver{}
}

// Resolve builds the parameter view of req according to specs.
func (r *Resolver) Resolve(req Parts, specs ParamSpecs) (ParamView, error) {
	return ParamView{}, errNotImplemented
}

// Rank returns the precedence rank of source.
func (r *Resolver) Rank(source Source) int {
	return 0
}

// NormalizeArray normalizes the values of an array parameter.
func (r *Resolver) NormalizeArray(key string, vals []string) ([]string, error) {
	return nil, errNotImplemented
}

// Get returns the winning value of key.
func (v ParamView) Get(key string) (string, bool) {
	return "", false
}

// All returns the winning values of key in occurrence order.
func (v ParamView) All(key string) []string {
	return nil
}

// Keys returns the resolved keys in ascending order.
func (v ParamView) Keys() []string {
	return nil
}

// Len returns the number of resolved keys.
func (v ParamView) Len() int {
	return 0
}

// Duplicate returns the occurrences of a repeated key.
func (v ParamView) Duplicate(key string) ([]Occurrence, error) {
	return nil, errNotImplemented
}

// Explain returns the resolution trace of key.
func (v ParamView) Explain(key string) Trace {
	return Trace{}
}

// CaseFold selects the key case policy of the resolver.
func CaseFold(policy CasePolicy) Option {
	return func(*resolverOptions) {}
}

// WithSourceOrder overrides the source precedence order.
func WithSourceOrder(sources ...Source) Option {
	return func(*resolverOptions) {}
}

// WithArrayLimit bounds the number of values of an array parameter.
func WithArrayLimit(n int) Option {
	return func(*resolverOptions) {}
}
