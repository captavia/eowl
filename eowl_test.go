package eowl

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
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

	t.Run("Run2 extraction abort stops subsequent", func(t *testing.T) {
		ctx := newMockCtx()
		ctx.bindJSONFn = func(dst any) error { return errors.New("bad json") }
		called := false
		_ = Run2(eng, ctx, ctx, func(c *mockCtx, p *Path[P], j *JSON[J]) (string, error) {
			called = true
			return "", nil
		})
		if called {
			t.Fatal("handler should not be called on extraction failure")
		}
		if !ctx.aborted || ctx.respStatus != http.StatusBadRequest {
			t.Fatalf("expected aborted 400, got aborted=%v status=%d", ctx.aborted, ctx.respStatus)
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

	t.Run("StatusCoder error", func(t *testing.T) {
		ctx := newMockCtx()
		_ = Run0(eng, ctx, ctx, func(c *mockCtx) (string, error) {
			return "", NewStatusError(http.StatusConflict, errors.New("already exists"))
		})
		if ctx.respStatus != http.StatusConflict || !ctx.aborted {
			t.Fatalf("expected aborted 409, got aborted=%v status=%d", ctx.aborted, ctx.respStatus)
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
