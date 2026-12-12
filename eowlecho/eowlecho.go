package eowlecho

import (
	"context"
	"net/http"
	"sync"

	"github.com/labstack/echo/v4"

	"github.com/captavia/eowl"
)

var defaultEchoBinder echo.DefaultBinder

// Unwrap extracts the underlying echo.Context from eowl.Context.
func Unwrap(ctx eowl.Context) echo.Context {
	if ctx == nil {
		return nil
	}
	c, _ := ctx.Native().(echo.Context)
	return c
}

// Wrap0 wraps a zero-extractor Echo handler.
func Wrap0[Res any](
	eng *eowl.Engine,
	h func(c echo.Context) (Res, error),
) echo.HandlerFunc {
	return func(c echo.Context) error {
		ec := acquireEchoCtx(c)
		err := eowl.Run0(eng, ec, c, h)
		releaseEchoCtx(ec)
		return err
	}
}

// Wrap1 wraps a 1-extractor Echo handler.
func Wrap1[T1 any, PT1 eowl.ExtractorPtr[T1], Res any](
	eng *eowl.Engine,
	h func(c echo.Context, t1 PT1) (Res, error),
) echo.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	return func(c echo.Context) error {
		ec := acquireEchoCtx(c)
		err := eowl.Run1(eng, ec, c, h)
		releaseEchoCtx(ec)
		return err
	}
}

// Wrap2 wraps a 2-extractor Echo handler.
func Wrap2[T1, T2 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], Res any](
	eng *eowl.Engine,
	h func(c echo.Context, t1 PT1, t2 PT2) (Res, error),
) echo.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	return func(c echo.Context) error {
		ec := acquireEchoCtx(c)
		err := eowl.Run2(eng, ec, c, h)
		releaseEchoCtx(ec)
		return err
	}
}

// Wrap3 wraps a 3-extractor Echo handler.
func Wrap3[T1, T2, T3 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], Res any](
	eng *eowl.Engine,
	h func(c echo.Context, t1 PT1, t2 PT2, t3 PT3) (Res, error),
) echo.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	return func(c echo.Context) error {
		ec := acquireEchoCtx(c)
		err := eowl.Run3(eng, ec, c, h)
		releaseEchoCtx(ec)
		return err
	}
}

// Wrap4 wraps a 4-extractor Echo handler.
func Wrap4[T1, T2, T3, T4 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], PT4 eowl.ExtractorPtr[T4], Res any](
	eng *eowl.Engine,
	h func(c echo.Context, t1 PT1, t2 PT2, t3 PT3, t4 PT4) (Res, error),
) echo.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	eowl.Check[T4, PT4](eng)
	return func(c echo.Context) error {
		ec := acquireEchoCtx(c)
		err := eowl.Run4(eng, ec, c, h)
		releaseEchoCtx(ec)
		return err
	}
}

// Wrap5 wraps a 5-extractor Echo handler.
func Wrap5[T1, T2, T3, T4, T5 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], PT4 eowl.ExtractorPtr[T4], PT5 eowl.ExtractorPtr[T5], Res any](
	eng *eowl.Engine,
	h func(c echo.Context, t1 PT1, t2 PT2, t3 PT3, t4 PT4, t5 PT5) (Res, error),
) echo.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	eowl.Check[T4, PT4](eng)
	eowl.Check[T5, PT5](eng)
	return func(c echo.Context) error {
		ec := acquireEchoCtx(c)
		err := eowl.Run5(eng, ec, c, h)
		releaseEchoCtx(ec)
		return err
	}
}

type echoCtx struct {
	c echo.Context
}

var echoCtxPool = sync.Pool{
	New: func() any { return new(echoCtx) },
}

func acquireEchoCtx(c echo.Context) *echoCtx {
	ec := echoCtxPool.Get().(*echoCtx)
	ec.c = c
	return ec
}

func releaseEchoCtx(ec *echoCtx) {
	ec.c = nil
	echoCtxPool.Put(ec)
}

func (e *echoCtx) validateIfConfigured(dst any) error {
	if echoInst := e.c.Echo(); echoInst != nil && echoInst.Validator != nil {
		return e.c.Validate(dst)
	}
	return nil
}

func (e *echoCtx) BindPath(dst any) error {
	if err := defaultEchoBinder.BindPathParams(e.c, dst); err != nil {
		return err
	}
	return e.validateIfConfigured(dst)
}

func (e *echoCtx) BindQuery(dst any) error {
	if err := defaultEchoBinder.BindQueryParams(e.c, dst); err != nil {
		return err
	}
	return e.validateIfConfigured(dst)
}

func (e *echoCtx) BindHeader(dst any) error {
	if err := defaultEchoBinder.BindHeaders(e.c, dst); err != nil {
		return err
	}
	return e.validateIfConfigured(dst)
}

func (e *echoCtx) BindJSON(dst any) error {
	req := e.c.Request()
	if req == nil || req.Body == nil || req.Body == http.NoBody || req.ContentLength == 0 {
		return eowl.ErrEmptyBody
	}
	if err := defaultEchoBinder.BindBody(e.c, dst); err != nil {
		return err
	}
	return e.validateIfConfigured(dst)
}

func (e *echoCtx) BindForm(dst any) error {
	if err := defaultEchoBinder.BindBody(e.c, dst); err != nil {
		return err
	}
	return e.validateIfConfigured(dst)
}

func (e *echoCtx) BindFile(dst any) error {
	if err := defaultEchoBinder.BindBody(e.c, dst); err != nil {
		return err
	}
	return e.validateIfConfigured(dst)
}

func (e *echoCtx) Header(name string) string {
	return e.c.Request().Header.Get(name)
}

func (e *echoCtx) Cookie(name string) (string, error) {
	ck, err := e.c.Cookie(name)
	if err != nil {
		return "", err
	}
	return ck.Value, nil
}

func (e *echoCtx) Get(key any) (any, bool) {
	if ks, ok := key.(string); ok {
		if v := e.c.Get(ks); v != nil {
			return v, true
		}
	}
	if v := e.c.Request().Context().Value(key); v != nil {
		return v, true
	}
	return nil, false
}

func (e *echoCtx) Set(key any, val any) {
	if ks, ok := key.(string); ok {
		e.c.Set(ks, val)
		return
	}
	req := e.c.Request()
	e.c.SetRequest(req.WithContext(context.WithValue(req.Context(), key, val)))
}

func (e *echoCtx) SetHeader(key, value string) {
	e.c.Response().Header().Set(key, value)
}

func (e *echoCtx) AddHeader(key, value string) {
	e.c.Response().Header().Add(key, value)
}

func (e *echoCtx) WriteStatus(code int) {
	_ = e.c.NoContent(code)
}

func (e *echoCtx) WriteBytes(code int, contentType string, data []byte) error {
	return e.c.Blob(code, contentType, data)
}

func (e *echoCtx) WriteJSON(code int, v any) error {
	return e.c.JSON(code, v)
}

func (e *echoCtx) Redirect(code int, location string) error {
	return e.c.Redirect(code, location)
}

func (e *echoCtx) RenderHTML(code int, name string, data any) error {
	if e.c.Echo().Renderer == nil {
		return eowl.ErrNoTemplateRenderer
	}
	return e.c.Render(code, name, data)
}

func (e *echoCtx) Abort() {}

func (e *echoCtx) Native() any { return e.c }
