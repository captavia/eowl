package eowl

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
)

// Extractor extracts and validates typed request input from Context.
type Extractor interface {
	Extract(ctx Context, eng *Engine) error
}

// ExtractorPtr constrains a pointer type *T that implements Extractor.
type ExtractorPtr[T any] interface {
	*T
	Extractor
}

// Defaulter populates default field values prior to binding.
type Defaulter interface {
	Default()
}

// Validator performs domain-level self validation after binding.
type Validator interface {
	Validate() error
}

type precheck interface {
	precheck(eng *Engine) error
}

func requireValue[T any](name string) error {
	t := reflect.TypeFor[T]()
	if t.Kind() == reflect.Pointer {
		return fmt.Errorf("eowl: %s[%s]: T must be a non-pointer type, use %s[%s]",
			name, t, name, t.Elem())
	}
	return nil
}

// Check runs optional registration-time validation on an Extractor type and panics on misuse.
// Adapters invoke Check once per Extractor when registering routes so invalid types fail fast at startup
// with zero per-request overhead.
func Check[T any, PT ExtractorPtr[T]](eng *Engine) {
	if c, ok := any(PT(new(T))).(precheck); ok {
		if err := c.precheck(resolveEngine(eng)); err != nil {
			panic(err)
		}
	}
}

func wrapBindError(source string, err error) error {
	var ext *ExtractError
	if errors.As(err, &ext) {
		return err
	}
	return &ExtractError{Status: http.StatusBadRequest, Source: source, Err: err}
}

func finishValidate[T any](dst *T, source string) error {
	if v, ok := any(dst).(Validator); ok {
		if err := v.Validate(); err != nil {
			return &ExtractError{Status: http.StatusBadRequest, Source: source, Err: err}
		}
	}
	return nil
}

// Path extracts route path parameters into T via Context.BindPath.
type Path[T any] struct{ Data T }

func (*Path[T]) precheck(_ *Engine) error { return requireValue[T]("Path") }

// Extract binds path parameters and runs validators.
func (p *Path[T]) Extract(ctx Context, eng *Engine) error {
	if d, ok := any(&p.Data).(Defaulter); ok {
		d.Default()
	}
	if err := ctx.BindPath(&p.Data); err != nil {
		return wrapBindError("path", err)
	}
	return finishValidate(&p.Data, "path")
}

// Query extracts URL query parameters into T via Context.BindQuery.
type Query[T any] struct{ Data T }

func (*Query[T]) precheck(_ *Engine) error { return requireValue[T]("Query") }

// Extract binds query parameters and runs validators.
func (q *Query[T]) Extract(ctx Context, eng *Engine) error {
	if d, ok := any(&q.Data).(Defaulter); ok {
		d.Default()
	}
	if err := ctx.BindQuery(&q.Data); err != nil {
		return wrapBindError("query", err)
	}
	return finishValidate(&q.Data, "query")
}

// Header extracts HTTP request headers into T via Context.BindHeader.
type Header[T any] struct{ Data T }

func (*Header[T]) precheck(_ *Engine) error { return requireValue[T]("Header") }

// Extract binds headers and runs validators.
func (h *Header[T]) Extract(ctx Context, eng *Engine) error {
	if d, ok := any(&h.Data).(Defaulter); ok {
		d.Default()
	}
	if err := ctx.BindHeader(&h.Data); err != nil {
		return wrapBindError("header", err)
	}
	return finishValidate(&h.Data, "header")
}

// JSON extracts and decodes a required JSON request body into T via Context.BindJSON.
type JSON[T any] struct{ Data T }

func (*JSON[T]) precheck(_ *Engine) error { return requireValue[T]("JSON") }

// Extract binds JSON body and runs validators.
func (j *JSON[T]) Extract(ctx Context, eng *Engine) error {
	if d, ok := any(&j.Data).(Defaulter); ok {
		d.Default()
	}
	if err := ctx.BindJSON(&j.Data); err != nil {
		if errors.Is(err, io.EOF) {
			return &ExtractError{Status: http.StatusBadRequest, Source: "json", Err: ErrEmptyBody}
		}
		return wrapBindError("json", err)
	}
	return finishValidate(&j.Data, "json")
}

// OptionalJSON extracts a JSON request body into T, allowing an empty body (preserving Defaulter values).
type OptionalJSON[T any] struct{ Data T }

func (*OptionalJSON[T]) precheck(_ *Engine) error { return requireValue[T]("OptionalJSON") }

// Extract binds JSON body when present and runs validators.
func (j *OptionalJSON[T]) Extract(ctx Context, eng *Engine) error {
	if d, ok := any(&j.Data).(Defaulter); ok {
		d.Default()
	}
	if err := ctx.BindJSON(&j.Data); err != nil {
		if !errors.Is(err, ErrEmptyBody) && !errors.Is(err, io.EOF) {
			return wrapBindError("json", err)
		}
	}
	return finishValidate(&j.Data, "json")
}

// Form extracts URL-encoded or multipart form data into T via Context.BindForm.
type Form[T any] struct{ Data T }

func (*Form[T]) precheck(_ *Engine) error { return requireValue[T]("Form") }

// Extract binds form fields and runs validators.
func (f *Form[T]) Extract(ctx Context, eng *Engine) error {
	if d, ok := any(&f.Data).(Defaulter); ok {
		d.Default()
	}
	if err := ctx.BindForm(&f.Data); err != nil {
		return wrapBindError("form", err)
	}
	return finishValidate(&f.Data, "form")
}

// File extracts multipart form files and fields into T via Context.BindFile.
type File[T any] struct{ Data T }

func (*File[T]) precheck(_ *Engine) error { return requireValue[T]("File") }

// Extract binds multipart form files/fields and runs validators.
func (f *File[T]) Extract(ctx Context, eng *Engine) error {
	if d, ok := any(&f.Data).(Defaulter); ok {
		d.Default()
	}
	if err := ctx.BindFile(&f.Data); err != nil {
		return wrapBindError("file", err)
	}
	return finishValidate(&f.Data, "file")
}

// Auth extracts authenticated claims/principal of type T from Context via Engine.AuthKey() or Engine.AuthFunc().
type Auth[T any] struct{ Data T }

func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// Extract looks up Engine.AuthKey() in Context, falling back to Engine.AuthFunc() when absent, and validates T.
func (a *Auth[T]) Extract(ctx Context, eng *Engine) error {
	eng = resolveEngine(eng)
	val, exists := ctx.Get(eng.authKey)
	if !exists || isNilValue(val) {
		if eng.authFunc == nil {
			return &ExtractError{Status: http.StatusUnauthorized, Source: "auth", Err: ErrUnauthorized}
		}
		var err error
		val, err = eng.authFunc(ctx)
		if err != nil {
			status := http.StatusUnauthorized
			var sc StatusCoder
			if errors.As(err, &sc) && sc.HTTPStatus() > 0 {
				status = sc.HTTPStatus()
			}
			return &ExtractError{Status: status, Source: "auth", Err: err}
		}
		if isNilValue(val) {
			return &ExtractError{Status: http.StatusUnauthorized, Source: "auth", Err: ErrUnauthorized}
		}
		ctx.Set(eng.authKey, val)
	}
	data, ok := val.(T)
	if !ok {
		return &ExtractError{Status: http.StatusInternalServerError, Source: "auth", Err: ErrAuthTypeMismatch}
	}
	a.Data = data
	if v, ok := any(&a.Data).(Validator); ok {
		if err := v.Validate(); err != nil {
			return &ExtractError{Status: http.StatusUnauthorized, Source: "auth", Err: err}
		}
	} else if v, ok := any(a.Data).(Validator); ok {
		if err := v.Validate(); err != nil {
			return &ExtractError{Status: http.StatusUnauthorized, Source: "auth", Err: err}
		}
	}
	return nil
}

// State extracts shared application state configured via Engine (WithState) as type T.
// T can be a concrete type, pointer, or interface satisfied by the registered state.
type State[T any] struct{ Data T }

func (*State[T]) precheck(eng *Engine) error {
	if eng.state == nil {
		return fmt.Errorf("eowl: State[%s]: %w", reflect.TypeFor[T](), ErrStateNotConfigured)
	}
	if _, ok := eng.state.(T); !ok {
		return fmt.Errorf("eowl: State[%s]: %w (got %T)", reflect.TypeFor[T](), ErrStateTypeMismatch, eng.state)
	}
	return nil
}

// Extract asserts Engine.State() to T with zero reflection.
func (s *State[T]) Extract(_ Context, eng *Engine) error {
	eng = resolveEngine(eng)
	if eng.state == nil {
		return &ExtractError{Status: http.StatusInternalServerError, Source: "state", Err: ErrStateNotConfigured}
	}
	data, ok := eng.state.(T)
	if !ok {
		return &ExtractError{Status: http.StatusInternalServerError, Source: "state", Err: ErrStateTypeMismatch}
	}
	s.Data = data
	return nil
}
