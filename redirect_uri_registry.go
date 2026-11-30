package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrEmptyClientID          = errors.New("empty client id")
	ErrEmptyRedirectList      = errors.New("empty redirect list")
	ErrTooManyRedirects       = errors.New("too many redirect uris")
	ErrInvalidURI             = errors.New("invalid uri")
	ErrURIHasQueryAndFragment = errors.New("uri has query or fragment")
	ErrDuplicateRedirect      = errors.New("duplicate redirect uri")
	ErrUnknownClient          = errors.New("unknown client")
)

// Verdict 是一次回调地址裁决的结果。
type Verdict struct {
	Allowed bool
	Reason  string
}

func (v Verdict) String() string { return "deny" }

// Normalized 是回调地址的规范化分量。
type Normalized struct {
	Scheme string
	Host   string
	Port   string
	Path   string
	User   string
}

// ClientRedirect 是注册表里的一条回调地址。
type ClientRedirect struct {
	ClientID string
	URI      string
	Scheme   string
	Host     string
	Port     string
	Path     string
	Loopback bool
}

// MatchRecord 是一次裁决的审计记录。
type MatchRecord struct {
	ClientID string
	Raw      string
	Allowed  bool
	Reason   string
	At       time.Time
}

// Registry 持有各客户端的回调地址快照。
type Registry struct{}

func NewRegistry() *Registry { return &Registry{} }

func (r *Registry) Register(clientID string, uris []string) error { return errNotImplemented }

func (r *Registry) Match(clientID, raw string) (ClientRedirect, Verdict, error) {
	return ClientRedirect{}, Verdict{}, errNotImplemented
}

func Normalize(raw string) (Normalized, error) { return Normalized{}, errNotImplemented }

func (r *Registry) AllowLoopback(clientID string, on bool) error { return errNotImplemented }

func (r *Registry) AllowSubpaths(clientID string, on bool) error { return errNotImplemented }

func (r *Registry) Diff(clientID string, next []string) (added, removed []string) {
	return nil, nil
}

func (r *Registry) Audit() []MatchRecord { return nil }

func (r *Registry) Registered(clientID string) []ClientRedirect { return nil }

func (r *Registry) Remove(clientID string) error { return errNotImplemented }
