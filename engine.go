package eowl

import (
	"errors"
	"net/http"
)

const (
	defaultAuthKey   = "claims"
	defaultMaxMemory = 32 << 20 // 32 MiB
)

// AuthFunc authenticates an incoming request and returns the principal/claims stored under Engine.AuthKey().
type AuthFunc func(ctx Context) (any, error)

// Engine holds configuration for extraction and response rendering.
type Engine struct {
	customResponder bool
	responder       Responder
	authKey         any
	authFunc        AuthFunc
	state           any
	maxMemory       int64
}

// Option configures an Engine.
type Option func(*Engine)

// WithResponder overrides how normal values and errors are written to Context.
func WithResponder(r Responder) Option {
	return func(e *Engine) {
		if r != nil {
			e.responder = r
			e.customResponder = true
		}
	}
}

// WithAuthKey sets the context lookup key used by Auth[T]. Defaults to "claims".
func WithAuthKey(key any) Option {
	return func(e *Engine) {
		if key != nil {
			e.authKey = key
		}
	}
}

// WithAuthFunc configures a request-level authentication function invoked by Auth[T] when Engine.AuthKey() is not already populated in Context.
func WithAuthFunc(fn AuthFunc) Option {
	return func(e *Engine) {
		if fn != nil {
			e.authFunc = fn
		}
	}
}

// WithState attaches shared application state to Engine for extraction via State[T].
// Both nil and typed-nil pointers are ignored so runtime State[T] extraction stays zero-reflection.
func WithState(state any) Option {
	return func(e *Engine) {
		if !isNilValue(state) {
			e.state = state
		}
	}
}

// WithMaxMemory sets the maxMemory threshold hint for multipart parsing. Defaults to 32 MiB.
func WithMaxMemory(maxMemory int64) Option {
	return func(e *Engine) {
		if maxMemory > 0 {
			e.maxMemory = maxMemory
		}
	}
}

// New creates a configured Engine with sensible defaults.
func New(opts ...Option) *Engine {
	e := &Engine{
		authKey:   defaultAuthKey,
		maxMemory: defaultMaxMemory,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	if e.responder == nil {
		e.responder = &DefaultResponder{}
	}
	return e
}

var defaultEngine = New()

// Default returns a shared Engine initialized with default settings.
func Default() *Engine {
	return defaultEngine
}

func resolveEngine(e *Engine) *Engine {
	if e != nil {
		return e
	}
	return defaultEngine
}

// Responder returns the configured Responder.
func (e *Engine) Responder() Responder { return e.responder }

// AuthKey returns the key used by Auth[T].
func (e *Engine) AuthKey() any { return e.authKey }

// AuthFunc returns the authentication function used by Auth[T], or nil if unset.
func (e *Engine) AuthFunc() AuthFunc { return e.authFunc }

// State returns the shared application state configured via WithState, or nil if unset.
func (e *Engine) State() any { return e.state }

// MaxMemory returns the multipart parsing memory limit.
func (e *Engine) MaxMemory() int64 { return e.maxMemory }

func (e *Engine) handleExtractError(ctx Context, err error) error {
	ctx.Abort()
	return e.responder.RespondError(ctx, err)
}

func (e *Engine) handleOK(ctx Context, res any) error {
	if cr, ok := res.(CustomResponse); ok {
		if writeErr := cr.WriteResponse(ctx); writeErr != nil {
			ctx.Abort()
			return e.responder.RespondError(ctx, writeErr)
		}
		return nil
	}

	if !e.customResponder {
		if jw, ok := ctx.(JSONWriter); ok {
			return jw.WriteJSON(http.StatusOK, res)
		}
	}
	return e.responder.RespondOK(ctx, res)
}

func (e *Engine) handleError(ctx Context, err error) error {
	var cr CustomResponse
	if errors.As(err, &cr) {
		ctx.Abort()
		if writeErr := cr.WriteResponse(ctx); writeErr != nil {
			return e.responder.RespondError(ctx, writeErr)
		}
		return nil
	}
	ctx.Abort()
	return e.responder.RespondError(ctx, err)
}
