package eowl

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestRun0Through5(t *testing.T) {
	type P struct{ ID string }
	type Q struct{ Filter string }
	type H struct{ Token string }
	type J struct{ Name string }
	type A struct{ User string }

	eng := New()

	t.Run("Run0", func(t *testing.T) {
		ctx := newMockCtx()
		err := Run0(eng, ctx, ctx, func(c *mockCtx) (map[string]string, error) {
			return map[string]string{"ok": "yes"}, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ctx.respStatus != http.StatusOK || string(ctx.respBody) != `{"ok":"yes"}` {
			t.Fatalf("unexpected resp: %d %s", ctx.respStatus, ctx.respBody)
		}
	})

	t.Run("Run5 success", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.bindPathFn = func(dst any) error { dst.(*P).ID = "1"; return nil }
		ctx.bindQueryFn = func(dst any) error { dst.(*Q).Filter = "active"; return nil }
		ctx.bindHeaderFn = func(dst any) error { dst.(*H).Token = "tok"; return nil }
		ctx.bindJSONFn = func(dst any) error { dst.(*J).Name = "bob"; return nil }
		ctx.Set("claims", A{User: "admin"})

		err := Run5(eng, ctx, ctx, func(c *mockCtx, p *Path[P], q *Query[Q], h *Header[H], j *JSON[J], a *Auth[A]) (string, error) {
			return fmt.Sprintf("%s:%s:%s:%s:%s", p.Data.ID, q.Data.Filter, h.Data.Token, j.Data.Name, a.Data.User), nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var out string
		_ = json.Unmarshal(ctx.respBody, &out)
		if out != "1:active:tok:bob:admin" {
			t.Fatalf("unexpected output: %q", out)
		}
	})

	t.Run("Run2 left-to-right extraction short-circuits subsequent extractors and handler", func(t *testing.T) {
		// 1) Auth failure in slot 1 must not trigger BindJSON in slot 2 or handler.
		ctxAuthFail := newMockCtx()
		jsonCalled := false
		ctxAuthFail.bindJSONFn = func(dst any) error {
			jsonCalled = true
			return nil
		}
		handlerCalled := false
		_ = Run2(eng, ctxAuthFail, ctxAuthFail, func(c *mockCtx, a *Auth[A], j *JSON[J]) (string, error) {
			handlerCalled = true
			return "", nil
		})
		if jsonCalled || handlerCalled {
			t.Fatalf("expected short-circuit on Auth failure, jsonCalled=%v handlerCalled=%v", jsonCalled, handlerCalled)
		}
		if !ctxAuthFail.aborted || ctxAuthFail.respStatus != http.StatusUnauthorized {
			t.Fatalf("expected aborted 401, got aborted=%v status=%d", ctxAuthFail.aborted, ctxAuthFail.respStatus)
		}

		// 2) Path bind failure in slot 1 must not trigger AuthFunc in slot 2 or handler.
		authCalled := false
		engWithAuth := New(WithAuthFunc(func(ctx Context) (any, error) {
			authCalled = true
			return A{User: "admin"}, nil
		}))
		ctxPathFail := newMockCtx()
		ctxPathFail.bindPathFn = func(dst any) error { return errors.New("bad path") }
		handlerCalled = false
		_ = Run2(engWithAuth, ctxPathFail, ctxPathFail, func(c *mockCtx, p *Path[P], a *Auth[A]) (string, error) {
			handlerCalled = true
			return "", nil
		})
		if authCalled || handlerCalled {
			t.Fatalf("expected short-circuit on Path failure, authCalled=%v handlerCalled=%v", authCalled, handlerCalled)
		}
		if !ctxPathFail.aborted || ctxPathFail.respStatus != http.StatusBadRequest {
			t.Fatalf("expected aborted 400, got aborted=%v status=%d", ctxPathFail.aborted, ctxPathFail.respStatus)
		}
	})
}

func TestCustomResponseAndWrappedError(t *testing.T) {
	eng := New()

	t.Run("direct CustomResponse return", func(t *testing.T) {
		ctx := newMockCtx()
		_ = Run0(eng, ctx, ctx, func(c *mockCtx) (*HTMLResponse, error) {
			return HTML("<h1>hi</h1>"), nil
		})
		if ctx.respStatus != http.StatusOK || string(ctx.respBody) != "<h1>hi</h1>" {
			t.Fatalf("unexpected html resp: %d %s", ctx.respStatus, ctx.respBody)
		}
	})

	t.Run("wrapped CustomResponse via error", func(t *testing.T) {
		ctx := newMockCtx()
		_ = Run0(eng, ctx, ctx, func(c *mockCtx) (string, error) {
			return "", fmt.Errorf("redirecting: %w", Redirect("/login"))
		})
		if ctx.redirectCode != http.StatusFound || ctx.redirectLoc != "/login" {
			t.Fatalf("expected 302 /login, got %d %q", ctx.redirectCode, ctx.redirectLoc)
		}
	})

	t.Run("NoContent", func(t *testing.T) {
		ctx := newMockCtx()
		_ = Run0(eng, ctx, ctx, func(c *mockCtx) (*NoContentResponse, error) {
			return NoContent(), nil
		})
		if ctx.respStatus != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", ctx.respStatus)
		}
	})

	t.Run("Raw response", func(t *testing.T) {
		ctx := newMockCtx()
		_ = Run0(eng, ctx, ctx, func(c *mockCtx) (*RawResponse, error) {
			return Raw(http.StatusCreated, "application/octet-stream", []byte{0x01, 0x02}), nil
		})
		if ctx.respStatus != http.StatusCreated || ctx.respContentType != "application/octet-stream" || string(ctx.respBody) != "\x01\x02" {
			t.Fatalf("unexpected raw resp: %d %q %v", ctx.respStatus, ctx.respContentType, ctx.respBody)
		}
	})

	t.Run("StatusCoder error", func(t *testing.T) {
		ctx := newMockCtx()
		_ = Run0(eng, ctx, ctx, func(c *mockCtx) (string, error) {
			return "", NewStatusError(http.StatusConflict, errors.New("already exists"))
		})
		if ctx.respStatus != http.StatusConflict || !ctx.aborted {
			t.Fatalf("expected aborted 409, got aborted=%v status=%d", ctx.aborted, ctx.respStatus)
		}
	})

	t.Run("CustomResponse write failure falls back to RespondError", func(t *testing.T) {
		ctxDirect := newMockCtx()
		ctxDirect.htmlErr = errors.New("template broken")
		_ = Run0(eng, ctxDirect, ctxDirect, func(c *mockCtx) (*HTMLResponse, error) {
			return HTMLTemplate("broken.html", nil), nil
		})
		if !ctxDirect.aborted || ctxDirect.respStatus != http.StatusInternalServerError {
			t.Fatalf("direct CustomResponse failure: expected aborted 500, got aborted=%v status=%d", ctxDirect.aborted, ctxDirect.respStatus)
		}

		ctxWrapped := newMockCtx()
		ctxWrapped.htmlErr = errors.New("template broken")
		_ = Run0(eng, ctxWrapped, ctxWrapped, func(c *mockCtx) (string, error) {
			return "", fmt.Errorf("wrap: %w", HTMLTemplate("broken.html", nil))
		})
		if !ctxWrapped.aborted || ctxWrapped.respStatus != http.StatusInternalServerError {
			t.Fatalf("wrapped CustomResponse failure: expected aborted 500, got aborted=%v status=%d", ctxWrapped.aborted, ctxWrapped.respStatus)
		}
	})
}

type nativeJSONMock struct {
	*mockCtx
	nativeCount int
}

func (n *nativeJSONMock) WriteJSON(code int, v any) error {
	n.nativeCount++
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return n.WriteBytes(code, "application/json", b)
}

func TestDefaultResponderNativeJSONWriter(t *testing.T) {
	ctxDefault := &nativeJSONMock{mockCtx: newMockCtx()}
	_ = Run0(New(), ctxDefault, ctxDefault, func(c *nativeJSONMock) (string, error) {
		return "ok", nil
	})
	if ctxDefault.nativeCount != 1 {
		t.Fatalf("expected JSONWriter fast path with default responder, got count=%d", ctxDefault.nativeCount)
	}

	type envelope struct {
		Code int `json:"code"`
		Data any `json:"data"`
	}
	var customCalled bool
	engCustom := New(WithResponder(&customEnvelopeResponder{
		onOK: func(ctx Context, data any) error {
			customCalled = true
			b, err := json.Marshal(envelope{Code: 0, Data: data})
			if err != nil {
				return err
			}
			return ctx.WriteBytes(http.StatusOK, "application/json", b)
		},
	}))
	ctxCustom := &nativeJSONMock{mockCtx: newMockCtx()}
	_ = Run0(engCustom, ctxCustom, ctxCustom, func(c *nativeJSONMock) (string, error) {
		return "ok", nil
	})
	if !customCalled || ctxCustom.nativeCount != 0 {
		t.Fatalf("expected custom responder to bypass JSONWriter fast path, customCalled=%v nativeCount=%d", customCalled, ctxCustom.nativeCount)
	}
}

type customEnvelopeResponder struct {
	onOK func(ctx Context, data any) error
}

func (c *customEnvelopeResponder) RespondOK(ctx Context, data any) error {
	return c.onOK(ctx, data)
}

func (c *customEnvelopeResponder) RespondError(ctx Context, err error) error {
	return (&DefaultResponder{}).RespondError(ctx, err)
}

func TestEngineConcurrentIsolation(t *testing.T) {
	type P struct{ ID string }
	type J struct {
		Name string `json:"name"`
	}
	type A struct{ User string }

	eng := New(
		WithState(&testSampleState{V: 7}),
		WithAuthFunc(func(ctx Context) (any, error) {
			auth := ctx.Header("Authorization")
			if !strings.HasPrefix(auth, "Bearer ") || len(auth) <= len("Bearer ") {
				return nil, ErrUnauthorized
			}
			return A{User: strings.TrimPrefix(auth, "Bearer ")}, nil
		}),
	)

	const workers = 32
	const iters = 30

	var wg sync.WaitGroup
	errCh := make(chan string, workers*iters)

	for g := 0; g < workers; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				ctx := newMockCtx()
				wantID := fmt.Sprintf("p-%d-%d", gid, i)
				wantUser := fmt.Sprintf("u-%d-%d", gid, i)
				wantName := fmt.Sprintf("n-%d-%d", gid, i)

				ctx.bindPathFn = func(dst any) error {
					dst.(*P).ID = wantID
					return nil
				}

				switch i % 5 {
				case 0:
					// Missing auth -> 401
					ctx.bindJSONFn = func(dst any) error {
						return json.Unmarshal([]byte(fmt.Sprintf(`{"name":%q}`, wantName)), dst)
					}
				case 1:
					// Invalid JSON -> 400
					ctx.headers["Authorization"] = "Bearer " + wantUser
					ctx.bindJSONFn = func(dst any) error {
						return json.Unmarshal([]byte(`{bad`), dst)
					}
				default:
					ctx.headers["Authorization"] = "Bearer " + wantUser
					ctx.bindJSONFn = func(dst any) error {
						return json.Unmarshal([]byte(fmt.Sprintf(`{"name":%q}`, wantName)), dst)
					}
				}

				_ = Run4(eng, ctx, ctx, func(_ *mockCtx, p *Path[P], j *JSON[J], a *Auth[A], st *State[*testSampleState]) (string, error) {
					return fmt.Sprintf("%s:%s:%s:%d", p.Data.ID, j.Data.Name, a.Data.User, st.Data.V), nil
				})

				switch i % 5 {
				case 0:
					if !ctx.aborted || ctx.respStatus != http.StatusUnauthorized {
						errCh <- fmt.Sprintf("g=%d i=%d: expected 401 aborted, got status=%d aborted=%v", gid, i, ctx.respStatus, ctx.aborted)
					}
				case 1:
					if !ctx.aborted || ctx.respStatus != http.StatusBadRequest {
						errCh <- fmt.Sprintf("g=%d i=%d: expected 400 aborted, got status=%d aborted=%v", gid, i, ctx.respStatus, ctx.aborted)
					}
				default:
					if ctx.respStatus != http.StatusOK {
						errCh <- fmt.Sprintf("g=%d i=%d: expected 200, got %d", gid, i, ctx.respStatus)
						continue
					}
					var got string
					if err := json.Unmarshal(ctx.respBody, &got); err != nil {
						errCh <- fmt.Sprintf("g=%d i=%d: decode failed: %v", gid, i, err)
						continue
					}
					want := fmt.Sprintf("%s:%s:%s:7", wantID, wantName, wantUser)
					if got != want {
						errCh <- fmt.Sprintf("g=%d i=%d: cross-talk got %q want %q", gid, i, got, want)
					}
				}
			}
		}(g)
	}

	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Fatal(msg)
	}
}
