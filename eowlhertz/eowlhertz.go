package eowlhertz

import (
	"context"
	"net/http"
	"sync"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/captavia/eowl"
)

// Unwrap extracts the native (context.Context, *app.RequestContext) pair from eowl.Context.
func Unwrap(ctx eowl.Context) (context.Context, *app.RequestContext) {
	if ctx == nil {
		return nil, nil
	}
	if hc, ok := ctx.Native().(*hertzCtx); ok {
		return hc.ctx, hc.rc
	}
	return nil, nil
}

// Wrap0 wraps a zero-extractor Hertz handler.
func Wrap0[Res any](
	eng *eowl.Engine,
	h func(ctx context.Context, c *app.RequestContext) (Res, error),
) app.HandlerFunc {
	return func(ctx context.Context, rc *app.RequestContext) {
		hc := acquireHertzCtx(ctx, rc)
		_ = eowl.Run0(eng, hc, hc, func(w *hertzCtx) (Res, error) {
			return h(w.ctx, w.rc)
		})
		releaseHertzCtx(hc)
	}
}

// Wrap1 wraps a 1-extractor Hertz handler.
func Wrap1[T1 any, PT1 eowl.ExtractorPtr[T1], Res any](
	eng *eowl.Engine,
	h func(ctx context.Context, c *app.RequestContext, t1 PT1) (Res, error),
) app.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	return func(ctx context.Context, rc *app.RequestContext) {
		hc := acquireHertzCtx(ctx, rc)
		_ = eowl.Run1(eng, hc, hc, func(w *hertzCtx, t1 PT1) (Res, error) {
			return h(w.ctx, w.rc, t1)
		})
		releaseHertzCtx(hc)
	}
}

// Wrap2 wraps a 2-extractor Hertz handler.
func Wrap2[T1, T2 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], Res any](
	eng *eowl.Engine,
	h func(ctx context.Context, c *app.RequestContext, t1 PT1, t2 PT2) (Res, error),
) app.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	return func(ctx context.Context, rc *app.RequestContext) {
		hc := acquireHertzCtx(ctx, rc)
		_ = eowl.Run2(eng, hc, hc, func(w *hertzCtx, t1 PT1, t2 PT2) (Res, error) {
			return h(w.ctx, w.rc, t1, t2)
		})
		releaseHertzCtx(hc)
	}
}

// Wrap3 wraps a 3-extractor Hertz handler.
func Wrap3[T1, T2, T3 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], Res any](
	eng *eowl.Engine,
	h func(ctx context.Context, c *app.RequestContext, t1 PT1, t2 PT2, t3 PT3) (Res, error),
) app.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	return func(ctx context.Context, rc *app.RequestContext) {
		hc := acquireHertzCtx(ctx, rc)
		_ = eowl.Run3(eng, hc, hc, func(w *hertzCtx, t1 PT1, t2 PT2, t3 PT3) (Res, error) {
			return h(w.ctx, w.rc, t1, t2, t3)
		})
		releaseHertzCtx(hc)
	}
}

// Wrap4 wraps a 4-extractor Hertz handler.
func Wrap4[T1, T2, T3, T4 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], PT4 eowl.ExtractorPtr[T4], Res any](
	eng *eowl.Engine,
	h func(ctx context.Context, c *app.RequestContext, t1 PT1, t2 PT2, t3 PT3, t4 PT4) (Res, error),
) app.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	eowl.Check[T4, PT4](eng)
	return func(ctx context.Context, rc *app.RequestContext) {
		hc := acquireHertzCtx(ctx, rc)
		_ = eowl.Run4(eng, hc, hc, func(w *hertzCtx, t1 PT1, t2 PT2, t3 PT3, t4 PT4) (Res, error) {
			return h(w.ctx, w.rc, t1, t2, t3, t4)
		})
		releaseHertzCtx(hc)
	}
}

// Wrap5 wraps a 5-extractor Hertz handler.
func Wrap5[T1, T2, T3, T4, T5 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], PT4 eowl.ExtractorPtr[T4], PT5 eowl.ExtractorPtr[T5], Res any](
	eng *eowl.Engine,
	h func(ctx context.Context, c *app.RequestContext, t1 PT1, t2 PT2, t3 PT3, t4 PT4, t5 PT5) (Res, error),
) app.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	eowl.Check[T4, PT4](eng)
	eowl.Check[T5, PT5](eng)
	return func(ctx context.Context, rc *app.RequestContext) {
		hc := acquireHertzCtx(ctx, rc)
		_ = eowl.Run5(eng, hc, hc, func(w *hertzCtx, t1 PT1, t2 PT2, t3 PT3, t4 PT4, t5 PT5) (Res, error) {
			return h(w.ctx, w.rc, t1, t2, t3, t4, t5)
		})
		releaseHertzCtx(hc)
	}
}

type hertzCtx struct {
	ctx context.Context
	rc  *app.RequestContext
}

var hertzCtxPool = sync.Pool{
	New: func() any { return new(hertzCtx) },
}

func acquireHertzCtx(ctx context.Context, rc *app.RequestContext) *hertzCtx {
	hc := hertzCtxPool.Get().(*hertzCtx)
	hc.ctx = ctx
	hc.rc = rc
	return hc
}

func releaseHertzCtx(hc *hertzCtx) {
	hc.ctx = nil
	hc.rc = nil
	hertzCtxPool.Put(hc)
}

func (h *hertzCtx) BindPath(dst any) error {
	return h.rc.BindPath(dst)
}

func (h *hertzCtx) BindQuery(dst any) error {
	return h.rc.BindQuery(dst)
}

func (h *hertzCtx) BindHeader(dst any) error {
	return h.rc.BindHeader(dst)
}

func (h *hertzCtx) BindJSON(dst any) error {
	b, err := h.rc.Body()
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return eowl.ErrEmptyBody
	}
	return h.rc.BindJSON(dst)
}

func (h *hertzCtx) BindForm(dst any) error {
	return h.rc.BindForm(dst)
}

func (h *hertzCtx) BindFile(dst any) error {
	return h.rc.BindForm(dst)
}

func (h *hertzCtx) Header(name string) string {
	return string(h.rc.GetHeader(name))
}

func (h *hertzCtx) Cookie(name string) (string, error) {
	ck := h.rc.Cookie(name)
	if len(ck) == 0 {
		return "", http.ErrNoCookie
	}
	return string(ck), nil
}

func (h *hertzCtx) Get(key any) (any, bool) {
	if ks, ok := key.(string); ok {
		if v, exists := h.rc.Get(ks); exists {
			return v, true
		}
	}
	if v := h.ctx.Value(key); v != nil {
		return v, true
	}
	return nil, false
}

func (h *hertzCtx) Set(key any, val any) {
	if ks, ok := key.(string); ok {
		h.rc.Set(ks, val)
		return
	}
	h.ctx = context.WithValue(h.ctx, key, val)
}

func (h *hertzCtx) SetHeader(key, value string) {
	h.rc.Header(key, value)
}

func (h *hertzCtx) AddHeader(key, value string) {
	h.rc.Response.Header.Add(key, value)
}

func (h *hertzCtx) WriteStatus(code int) {
	h.rc.Status(code)
}

func (h *hertzCtx) WriteBytes(code int, contentType string, data []byte) error {
	h.rc.Data(code, contentType, data)
	return nil
}

func (h *hertzCtx) WriteJSON(code int, v any) error {
	h.rc.JSON(code, v)
	return nil
}

func (h *hertzCtx) Redirect(code int, location string) error {
	h.rc.Redirect(code, []byte(location))
	return nil
}

func (h *hertzCtx) RenderHTML(code int, name string, data any) error {
	if h.rc.HTMLRender == nil {
		return eowl.ErrNoTemplateRenderer
	}
	h.rc.HTML(code, name, data)
	return nil
}

func (h *hertzCtx) Abort() {
	h.rc.Abort()
}

func (h *hertzCtx) Native() any { return h }
