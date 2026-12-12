package eowl

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mockCtx struct {
	stdCtx       context.Context
	kv           map[any]any
	headers      map[string]string
	cookies      map[string]string
	bindPathFn   func(dst any) error
	bindQueryFn  func(dst any) error
	bindHeaderFn func(dst any) error
	bindJSONFn   func(dst any) error
	bindFormFn   func(dst any) error
	bindFileFn   func(dst any) error

	respStatus      int
	respHeaders     http.Header
	respContentType string
	respBody        []byte
	redirectCode    int
	redirectLoc     string
	htmlCode        int
	htmlTpl         string
	htmlData        any
	htmlErr         error
	aborted         bool
}

func newMockCtx() *mockCtx {
	return &mockCtx{
		stdCtx:      context.Background(),
		kv:          make(map[any]any),
		headers:     make(map[string]string),
		cookies:     make(map[string]string),
		respHeaders: make(http.Header),
	}
}

func (m *mockCtx) BindPath(dst any) error {
	if m.bindPathFn != nil {
		return m.bindPathFn(dst)
	}
	return nil
}
func (m *mockCtx) BindQuery(dst any) error {
	if m.bindQueryFn != nil {
		return m.bindQueryFn(dst)
	}
	return nil
}
func (m *mockCtx) BindHeader(dst any) error {
	if m.bindHeaderFn != nil {
		return m.bindHeaderFn(dst)
	}
	return nil
}
func (m *mockCtx) BindJSON(dst any) error {
	if m.bindJSONFn != nil {
		return m.bindJSONFn(dst)
	}
	return ErrEmptyBody
}
func (m *mockCtx) BindForm(dst any) error {
	if m.bindFormFn != nil {
		return m.bindFormFn(dst)
	}
	return nil
}
func (m *mockCtx) BindFile(dst any) error {
	if m.bindFileFn != nil {
		return m.bindFileFn(dst)
	}
	return nil
}

func (m *mockCtx) Header(name string) string {
	for k, v := range m.headers {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}
func (m *mockCtx) Cookie(name string) (string, error) {
	if v, ok := m.cookies[name]; ok {
		return v, nil
	}
	return "", http.ErrNoCookie
}

func (m *mockCtx) Get(key any) (any, bool) {
	if v, ok := m.kv[key]; ok {
		return v, true
	}
	if m.stdCtx != nil {
		if v := m.stdCtx.Value(key); v != nil {
			return v, true
		}
	}
	return nil, false
}
func (m *mockCtx) Set(key, val any)      { m.kv[key] = val }
func (m *mockCtx) SetHeader(k, v string) { m.respHeaders.Set(k, v) }
func (m *mockCtx) AddHeader(k, v string) { m.respHeaders.Add(k, v) }
func (m *mockCtx) WriteStatus(code int)  { m.respStatus = code }
func (m *mockCtx) WriteBytes(code int, ct string, data []byte) error {
	m.respStatus = code
	m.respContentType = ct
	m.respBody = append([]byte(nil), data...)
	return nil
}
func (m *mockCtx) Redirect(code int, loc string) error {
	m.redirectCode = code
	m.redirectLoc = loc
	m.respStatus = code
	return nil
}
func (m *mockCtx) RenderHTML(code int, name string, data any) error {
	if m.htmlErr != nil {
		return m.htmlErr
	}
	m.htmlCode = code
	m.htmlTpl = name
	m.htmlData = data
	m.respStatus = code
	return nil
}
func (m *mockCtx) Abort()      { m.aborted = true }
func (m *mockCtx) Native() any { return m }

type orderedReq struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Log   []string
}

func (r *orderedReq) Default() {
	r.Name = "default-name"
	r.Count = 10
	r.Log = append(r.Log, "default")
}

func (r *orderedReq) Validate() error {
	r.Log = append(r.Log, "self-validate")
	if r.Count < 0 {
		return errors.New("count must be >= 0")
	}
	return nil
}

func TestExtractorLifecycleOrder(t *testing.T) {
	eng := New()

	ctx := newMockCtx()
	ctx.bindJSONFn = func(dst any) error {
		return json.Unmarshal([]byte(`{"name":"custom"}`), dst)
	}

	var j JSON[orderedReq]
	if err := j.Extract(ctx, eng); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if j.Data.Name != "custom" || j.Data.Count != 10 {
		t.Fatalf("expected default count=10 preserved and name overridden, got %+v", j.Data)
	}
	wantOrder := "default,self-validate"
	if got := strings.Join(j.Data.Log, ","); got != wantOrder {
		t.Fatalf("expected order %q, got %q", wantOrder, got)
	}
}

func TestJSONVsOptionalJSONEmptyBody(t *testing.T) {
	ctx := newMockCtx() // default returns ErrEmptyBody

	var req JSON[orderedReq]
	err := req.Extract(ctx, Default())
	if !errors.Is(err, ErrEmptyBody) {
		t.Fatalf("expected ErrEmptyBody for JSON, got %v", err)
	}

	var opt OptionalJSON[orderedReq]
	if err := opt.Extract(ctx, Default()); err != nil {
		t.Fatalf("expected OptionalJSON to allow empty body, got %v", err)
	}
	if opt.Data.Name != "default-name" || opt.Data.Count != 10 {
		t.Fatalf("expected defaults preserved on OptionalJSON, got %+v", opt.Data)
	}
}

func TestJSONValidatorFailure(t *testing.T) {
	ctx := newMockCtx()
	ctx.bindJSONFn = func(dst any) error {
		return json.Unmarshal([]byte(`{"count":-1}`), dst)
	}
	var req JSON[orderedReq]
	err := req.Extract(ctx, Default())
	if err == nil {
		t.Fatal("expected validation failure")
	}
	if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusBadRequest {
		t.Fatalf("expected 400 status, got %v", err)
	}
}

func TestAuthExtractor(t *testing.T) {
	type claims struct {
		UserID int
	}

	t.Run("missing returns 401", func(t *testing.T) {
		ctx := newMockCtx()
		var a Auth[claims]
		err := a.Extract(ctx, Default())
		if !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("expected ErrUnauthorized, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %v", err)
		}
	})

	t.Run("type mismatch returns 500", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.Set("claims", "wrong-type")
		var a Auth[claims]
		err := a.Extract(ctx, Default())
		if !errors.Is(err, ErrAuthTypeMismatch) {
			t.Fatalf("expected ErrAuthTypeMismatch, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %v", err)
		}
	})

	t.Run("custom key and std context fallback", func(t *testing.T) {
		type ctxKey struct{}
		eng := New(WithAuthKey(ctxKey{}))
		ctx := newMockCtx()
		ctx.stdCtx = context.WithValue(context.Background(), ctxKey{}, claims{UserID: 99})

		var a Auth[claims]
		if err := a.Extract(ctx, eng); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if a.Data.UserID != 99 {
			t.Fatalf("expected UserID=99, got %+v", a.Data)
		}
	})
}

type ptrClaims struct {
	Expired bool
	Calls   int
}

func (c *ptrClaims) Validate() error {
	c.Calls++
	if c.Expired {
		return errors.New("token expired")
	}
	return nil
}

type valClaims struct {
	Expired bool
	Calls   *int
}

func (c valClaims) Validate() error {
	if c.Calls != nil {
		*c.Calls++
	}
	if c.Expired {
		return errors.New("value token expired")
	}
	return nil
}

func TestAuthPointerAndValueValidator(t *testing.T) {
	t.Run("pointer T invalid claims rejected with 401", func(t *testing.T) {
		ctx := newMockCtx()
		pc := &ptrClaims{Expired: true}
		ctx.Set("claims", pc)

		var a Auth[*ptrClaims]
		err := a.Extract(ctx, Default())
		if err == nil {
			t.Fatal("expected validation error for expired *ptrClaims, got nil")
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %v", err)
		}
		if pc.Calls != 1 {
			t.Fatalf("expected Validate called once, got %d", pc.Calls)
		}
	})

	t.Run("pointer T valid claims called once", func(t *testing.T) {
		ctx := newMockCtx()
		pc := &ptrClaims{Expired: false}
		ctx.Set("claims", pc)

		var a Auth[*ptrClaims]
		if err := a.Extract(ctx, Default()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if pc.Calls != 1 {
			t.Fatalf("expected Validate called once, got %d", pc.Calls)
		}
	})

	t.Run("value T with pointer receiver Validate rejected with 401", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.Set("claims", ptrClaims{Expired: true})

		var a Auth[ptrClaims]
		err := a.Extract(ctx, Default())
		if err == nil {
			t.Fatal("expected validation error for expired ptrClaims")
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %v", err)
		}
		if a.Data.Calls != 1 {
			t.Fatalf("expected Validate called once, got %d", a.Data.Calls)
		}
	})

	t.Run("value T with value receiver Validate called once", func(t *testing.T) {
		calls := 0
		ctx := newMockCtx()
		ctx.Set("claims", valClaims{Expired: false, Calls: &calls})

		var a Auth[valClaims]
		if err := a.Extract(ctx, Default()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if calls != 1 {
			t.Fatalf("expected Validate called once, got %d", calls)
		}
	})
}

func assertPanicsContains(t *testing.T, name string, substr string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("%s: expected panic, got nil", name)
		}
		msg := strings.ToLower(strings.TrimSpace(toString(r)))
		if !strings.Contains(msg, strings.ToLower(substr)) {
			t.Fatalf("%s: expected panic containing %q, got %v", name, substr, r)
		}
	}()
	fn()
}

func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case error:
		return x.Error()
	default:
		return ""
	}
}

type testStateReader interface {
	ReadV() int
}

type testSampleState struct {
	V int
}

func (s *testSampleState) ReadV() int { return s.V }

func TestPrecheck(t *testing.T) {
	type sample struct{ V int }

	assertPanicsContains(t, "Path[*sample]", "use Path[", func() {
		Check[Path[*sample], *Path[*sample]](nil)
	})
	assertPanicsContains(t, "Query[*sample]", "use Query[", func() {
		Check[Query[*sample], *Query[*sample]](nil)
	})
	assertPanicsContains(t, "Header[*sample]", "use Header[", func() {
		Check[Header[*sample], *Header[*sample]](nil)
	})
	assertPanicsContains(t, "JSON[*sample]", "use JSON[", func() {
		Check[JSON[*sample], *JSON[*sample]](nil)
	})
	assertPanicsContains(t, "OptionalJSON[*sample]", "use OptionalJSON[", func() {
		Check[OptionalJSON[*sample], *OptionalJSON[*sample]](nil)
	})
	assertPanicsContains(t, "Form[*sample]", "use Form[", func() {
		Check[Form[*sample], *Form[*sample]](nil)
	})
	assertPanicsContains(t, "File[*sample]", "use File[", func() {
		Check[File[*sample], *File[*sample]](nil)
	})

	assertPanicsContains(t, "State missing", "not configured", func() {
		Check[State[*testSampleState], *State[*testSampleState]](New())
	})
	assertPanicsContains(t, "State typed-nil", "not configured", func() {
		Check[State[*testSampleState], *State[*testSampleState]](New(WithState((*testSampleState)(nil))))
	})
	assertPanicsContains(t, "State mismatch", "type mismatch", func() {
		Check[State[*testSampleState], *State[*testSampleState]](New(WithState("wrong-state")))
	})

	// Allowed types must not panic:
	Check[Auth[*sample], *Auth[*sample]](nil)
	Check[Auth[sample], *Auth[sample]](nil)
	Check[JSON[sample], *JSON[sample]](nil)
	Check[JSON[string], *JSON[string]](nil)
	Check[JSON[[]int], *JSON[[]int]](nil)
	Check[JSON[map[string]any], *JSON[map[string]any]](nil)

	engState := New(WithState(&testSampleState{V: 7}))
	Check[State[*testSampleState], *State[*testSampleState]](engState)
	Check[State[testStateReader], *State[testStateReader]](engState)
}

func TestJSONNonStruct(t *testing.T) {
	t.Run("JSON[string]", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.bindJSONFn = func(dst any) error {
			return json.Unmarshal([]byte(`"hello"`), dst)
		}
		var j JSON[string]
		if err := j.Extract(ctx, Default()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if j.Data != "hello" {
			t.Fatalf("expected hello, got %q", j.Data)
		}
	})

	t.Run("JSON[[]int]", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.bindJSONFn = func(dst any) error {
			return json.Unmarshal([]byte(`[1,2,3]`), dst)
		}
		var j JSON[[]int]
		if err := j.Extract(ctx, Default()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(j.Data) != 3 || j.Data[2] != 3 {
			t.Fatalf("expected [1 2 3], got %v", j.Data)
		}
	})

	t.Run("JSON[map[string]any]", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.bindJSONFn = func(dst any) error {
			return json.Unmarshal([]byte(`{"k":"v"}`), dst)
		}
		var j JSON[map[string]any]
		if err := j.Extract(ctx, Default()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if j.Data["k"] != "v" {
			t.Fatalf("expected k=v, got %v", j.Data)
		}
	})
}

type authFuncClaims struct {
	User    string
	Expired bool
	Calls   int
}

func (c *authFuncClaims) Validate() error {
	c.Calls++
	if c.Expired {
		return errors.New("expired")
	}
	return nil
}

func TestAuthFunc(t *testing.T) {
	t.Run("header auth success, caches into ctx, Validate runs", func(t *testing.T) {
		calls := 0
		eng := New(WithAuthFunc(func(ctx Context) (any, error) {
			calls++
			tok := strings.TrimPrefix(ctx.Header("Authorization"), "Bearer ")
			if tok == "" {
				return nil, ErrUnauthorized
			}
			return &authFuncClaims{User: tok}, nil
		}))

		ctx := newMockCtx()
		ctx.headers["authorization"] = "Bearer u-99"

		var a1 Auth[*authFuncClaims]
		if err := a1.Extract(ctx, eng); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if a1.Data.User != "u-99" || a1.Data.Calls != 1 {
			t.Fatalf("unexpected claims: %+v", a1.Data)
		}

		// Second extraction reuses cached ctx value without invoking authFunc again.
		var a2 Auth[*authFuncClaims]
		if err := a2.Extract(ctx, eng); err != nil {
			t.Fatalf("unexpected error on second extract: %v", err)
		}
		if calls != 1 {
			t.Fatalf("expected authFunc called once (cached in ctx), got %d", calls)
		}
	})

	t.Run("cookie auth success", func(t *testing.T) {
		eng := New(WithAuthFunc(func(ctx Context) (any, error) {
			sid, err := ctx.Cookie("session")
			if err != nil {
				return nil, err
			}
			return authFuncClaims{User: sid}, nil
		}))

		ctx := newMockCtx()
		ctx.cookies["session"] = "sess-42"

		var a Auth[authFuncClaims]
		if err := a.Extract(ctx, eng); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if a.Data.User != "sess-42" || a.Data.Calls != 1 {
			t.Fatalf("expected sess-42 with Calls=1, got %+v", a.Data)
		}
	})

	t.Run("error defaults to 401 and honors StatusCoder", func(t *testing.T) {
		eng := New(WithAuthFunc(func(ctx Context) (any, error) {
			if ctx.Header("X-Forbidden") == "1" {
				return nil, NewStatusError(http.StatusForbidden, errors.New("forbidden"))
			}
			return nil, errors.New("bad token")
		}))

		ctx401 := newMockCtx()
		var a1 Auth[authFuncClaims]
		err := a1.Extract(ctx401, eng)
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %v", err)
		}

		ctx403 := newMockCtx()
		ctx403.headers["X-Forbidden"] = "1"
		var a2 Auth[authFuncClaims]
		err = a2.Extract(ctx403, eng)
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusForbidden {
			t.Fatalf("expected 403, got %v", err)
		}
	})

	t.Run("nil value without error returns 401", func(t *testing.T) {
		eng := New(WithAuthFunc(func(ctx Context) (any, error) {
			return nil, nil
		}))
		var a Auth[authFuncClaims]
		err := a.Extract(newMockCtx(), eng)
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401 for nil value, got %v", err)
		}
	})

	t.Run("pre-populated KV skips authFunc", func(t *testing.T) {
		calls := 0
		eng := New(WithAuthFunc(func(ctx Context) (any, error) {
			calls++
			return nil, ErrUnauthorized
		}))

		ctx := newMockCtx()
		ctx.Set(eng.AuthKey(), authFuncClaims{User: "from-mw"})

		var a Auth[authFuncClaims]
		if err := a.Extract(ctx, eng); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if a.Data.User != "from-mw" || calls != 0 {
			t.Fatalf("expected middleware KV bypass (calls=0), got user=%q calls=%d", a.Data.User, calls)
		}
	})
}

func TestAuthTypedNil(t *testing.T) {
	t.Run("typed-nil ptrClaims in KV without AuthFunc returns 401", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.Set("claims", (*ptrClaims)(nil))

		var a Auth[*ptrClaims]
		err := a.Extract(ctx, Default())
		if !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("expected ErrUnauthorized, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %v", err)
		}
	})

	t.Run("typed-nil valClaims pointer in KV without AuthFunc returns 401", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.Set("claims", (*valClaims)(nil))

		var a Auth[*valClaims]
		err := a.Extract(ctx, Default())
		if !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("expected ErrUnauthorized, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %v", err)
		}
	})

	t.Run("typed-nil in KV falls back to AuthFunc and succeeds", func(t *testing.T) {
		calls := 0
		eng := New(WithAuthFunc(func(ctx Context) (any, error) {
			calls++
			return &ptrClaims{}, nil
		}))
		ctx := newMockCtx()
		ctx.Set(eng.AuthKey(), (*ptrClaims)(nil))

		var a Auth[*ptrClaims]
		if err := a.Extract(ctx, eng); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if calls != 1 || a.Data == nil || a.Data.Calls != 1 {
			t.Fatalf("expected AuthFunc fallback once and validated non-nil claims, got calls=%d data=%+v", calls, a.Data)
		}
	})

	t.Run("AuthFunc returning typed-nil returns 401 without caching", func(t *testing.T) {
		eng := New(WithAuthFunc(func(ctx Context) (any, error) {
			return (*ptrClaims)(nil), nil
		}))
		ctx := newMockCtx()

		var a Auth[*ptrClaims]
		err := a.Extract(ctx, eng)
		if !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("expected ErrUnauthorized, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %v", err)
		}
		if _, cached := ctx.Get(eng.AuthKey()); cached {
			t.Fatalf("expected typed-nil not cached in ctx")
		}
	})

	t.Run("interface Auth[Validator] receiving typed-nil returns 401", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.Set("claims", (*ptrClaims)(nil))

		var a Auth[Validator]
		err := a.Extract(ctx, Default())
		if !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("expected ErrUnauthorized, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %v", err)
		}
	})
}

func TestStateExtractor(t *testing.T) {
	t.Run("concrete pointer", func(t *testing.T) {
		eng := New(WithState(&testSampleState{V: 42}))
		var st State[*testSampleState]
		if err := st.Extract(newMockCtx(), eng); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if st.Data == nil || st.Data.V != 42 {
			t.Fatalf("unexpected state: %+v", st.Data)
		}
	})

	t.Run("concrete value", func(t *testing.T) {
		eng := New(WithState(testSampleState{V: 99}))
		var st State[testSampleState]
		if err := st.Extract(newMockCtx(), eng); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if st.Data.V != 99 {
			t.Fatalf("unexpected state: %+v", st.Data)
		}
	})

	t.Run("interface extraction", func(t *testing.T) {
		eng := New(WithState(&testSampleState{V: 7}))
		var st State[testStateReader]
		if err := st.Extract(newMockCtx(), eng); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if st.Data == nil || st.Data.ReadV() != 7 {
			t.Fatalf("unexpected interface state: %v", st.Data)
		}
	})

	t.Run("missing state returns 500 ErrStateNotConfigured", func(t *testing.T) {
		var st State[*testSampleState]
		err := st.Extract(newMockCtx(), New())
		if !errors.Is(err, ErrStateNotConfigured) {
			t.Fatalf("expected ErrStateNotConfigured, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %v", err)
		}
	})

	t.Run("typed-nil WithState ignored and returns 500", func(t *testing.T) {
		eng := New(WithState((*testSampleState)(nil)))
		if eng.State() != nil {
			t.Fatalf("expected eng.State() nil for typed-nil input, got %#v", eng.State())
		}
		var st State[*testSampleState]
		err := st.Extract(newMockCtx(), eng)
		if !errors.Is(err, ErrStateNotConfigured) {
			t.Fatalf("expected ErrStateNotConfigured, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %v", err)
		}
	})

	t.Run("type mismatch returns 500 ErrStateTypeMismatch", func(t *testing.T) {
		eng := New(WithState("not-a-struct"))
		var st State[*testSampleState]
		err := st.Extract(newMockCtx(), eng)
		if !errors.Is(err, ErrStateTypeMismatch) {
			t.Fatalf("expected ErrStateTypeMismatch, got %v", err)
		}
		if sc, ok := err.(StatusCoder); !ok || sc.HTTPStatus() != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %v", err)
		}
	})

	t.Run("Run2 combines Path and State", func(t *testing.T) {
		type P struct{ ID string }
		eng := New(WithState(&testSampleState{V: 11}))
		ctx := newMockCtx()
		ctx.bindPathFn = func(dst any) error {
			dst.(*P).ID = "item-1"
			return nil
		}
		err := Run2(eng, ctx, ctx, func(_ *mockCtx, p *Path[P], st *State[*testSampleState]) (map[string]any, error) {
			return map[string]any{"id": p.Data.ID, "v": st.Data.V}, nil
		})
		if err != nil {
			t.Fatalf("unexpected Run2 error: %v", err)
		}
		var out map[string]any
		if err := json.Unmarshal(ctx.respBody, &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out["id"] != "item-1" || out["v"] != float64(11) {
			t.Fatalf("unexpected Run2 response: %v", out)
		}
	})
}

type zeroOverrideReq struct {
	Count   int    `json:"count"`
	Enabled bool   `json:"enabled"`
	Role    string `json:"role"`
}

func (r *zeroOverrideReq) Default() {
	r.Count = 10
	r.Enabled = true
	r.Role = "member"
}

func TestDefaulterExplicitZeroValuePreserved(t *testing.T) {
	ctx := newMockCtx()
	ctx.bindJSONFn = func(dst any) error {
		return json.Unmarshal([]byte(`{"count":0,"enabled":false,"role":""}`), dst)
	}

	var req JSON[zeroOverrideReq]
	if err := req.Extract(ctx, Default()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Data.Count != 0 || req.Data.Enabled != false || req.Data.Role != "" {
		t.Fatalf("expected explicit zero values to override defaults, got %+v", req.Data)
	}
}

type requiredNameOptReq struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

func (r *requiredNameOptReq) Default() {
	r.Role = "guest"
}

func (r *requiredNameOptReq) Validate() error {
	if r.Name == "" {
		return errors.New("name is required")
	}
	return nil
}

func TestOptionalJSONSecurityBoundaries(t *testing.T) {
	eng := Default()

	t.Run("io.EOF maps to ErrEmptyBody for JSON and preserves defaults for OptionalJSON", func(t *testing.T) {
		ctxEOF := newMockCtx()
		ctxEOF.bindJSONFn = func(any) error { return io.EOF }

		var req JSON[orderedReq]
		err := req.Extract(ctxEOF, eng)
		if !errors.Is(err, ErrEmptyBody) {
			t.Fatalf("expected ErrEmptyBody for JSON on io.EOF, got %v", err)
		}
		var ext *ExtractError
		if !errors.As(err, &ext) || ext.HTTPStatus() != http.StatusBadRequest || ext.Source != "json" {
			t.Fatalf("expected 400 json ExtractError, got %#v", err)
		}

		var opt OptionalJSON[orderedReq]
		if err := opt.Extract(ctxEOF, eng); err != nil {
			t.Fatalf("expected OptionalJSON to allow io.EOF, got %v", err)
		}
		if opt.Data.Name != "default-name" || opt.Data.Count != 10 {
			t.Fatalf("expected defaults preserved on OptionalJSON io.EOF, got %+v", opt.Data)
		}
	})

	t.Run("OptionalJSON empty body does not bypass Validate", func(t *testing.T) {
		for _, emptyErr := range []error{ErrEmptyBody, io.EOF} {
			ctx := newMockCtx()
			ctx.bindJSONFn = func(any) error { return emptyErr }

			var opt OptionalJSON[requiredNameOptReq]
			err := opt.Extract(ctx, eng)
			if err == nil {
				t.Fatalf("expected Validate() error on empty body (%v), got nil", emptyErr)
			}
			var ext *ExtractError
			if !errors.As(err, &ext) || ext.HTTPStatus() != http.StatusBadRequest || ext.Source != "json" {
				t.Fatalf("expected 400 json ExtractError, got %#v", err)
			}
		}
	})

	t.Run("OptionalJSON malformed JSON fails with 400 instead of falling back to defaults", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.bindJSONFn = func(dst any) error {
			return json.Unmarshal([]byte(`{bad`), dst)
		}

		var opt OptionalJSON[orderedReq]
		err := opt.Extract(ctx, eng)
		if err == nil {
			t.Fatal("expected syntax error on malformed JSON, got nil")
		}
		var ext *ExtractError
		if !errors.As(err, &ext) || ext.HTTPStatus() != http.StatusBadRequest || ext.Source != "json" {
			t.Fatalf("expected 400 json ExtractError, got %#v", err)
		}
	})
}
