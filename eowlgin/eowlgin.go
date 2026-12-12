package eowlgin

import (
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"github.com/captavia/eowl"
)

// Unwrap extracts the underlying *gin.Context from eowl.Context.
func Unwrap(ctx eowl.Context) *gin.Context {
	if ctx == nil {
		return nil
	}
	c, _ := ctx.Native().(*gin.Context)
	return c
}

// Wrap0 wraps a zero-extractor Gin handler.
func Wrap0[Res any](
	eng *eowl.Engine,
	h func(c *gin.Context) (Res, error),
) gin.HandlerFunc {
	return func(c *gin.Context) {
		gc := acquireGinCtx(c)
		_ = eowl.Run0(eng, gc, c, h)
		releaseGinCtx(gc)
	}
}

// Wrap1 wraps a 1-extractor Gin handler.
func Wrap1[T1 any, PT1 eowl.ExtractorPtr[T1], Res any](
	eng *eowl.Engine,
	h func(c *gin.Context, t1 PT1) (Res, error),
) gin.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	return func(c *gin.Context) {
		gc := acquireGinCtx(c)
		_ = eowl.Run1(eng, gc, c, h)
		releaseGinCtx(gc)
	}
}

// Wrap2 wraps a 2-extractor Gin handler.
func Wrap2[T1, T2 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], Res any](
	eng *eowl.Engine,
	h func(c *gin.Context, t1 PT1, t2 PT2) (Res, error),
) gin.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	return func(c *gin.Context) {
		gc := acquireGinCtx(c)
		_ = eowl.Run2(eng, gc, c, h)
		releaseGinCtx(gc)
	}
}

// Wrap3 wraps a 3-extractor Gin handler.
func Wrap3[T1, T2, T3 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], Res any](
	eng *eowl.Engine,
	h func(c *gin.Context, t1 PT1, t2 PT2, t3 PT3) (Res, error),
) gin.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	return func(c *gin.Context) {
		gc := acquireGinCtx(c)
		_ = eowl.Run3(eng, gc, c, h)
		releaseGinCtx(gc)
	}
}

// Wrap4 wraps a 4-extractor Gin handler.
func Wrap4[T1, T2, T3, T4 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], PT4 eowl.ExtractorPtr[T4], Res any](
	eng *eowl.Engine,
	h func(c *gin.Context, t1 PT1, t2 PT2, t3 PT3, t4 PT4) (Res, error),
) gin.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	eowl.Check[T4, PT4](eng)
	return func(c *gin.Context) {
		gc := acquireGinCtx(c)
		_ = eowl.Run4(eng, gc, c, h)
		releaseGinCtx(gc)
	}
}

// Wrap5 wraps a 5-extractor Gin handler.
func Wrap5[T1, T2, T3, T4, T5 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], PT4 eowl.ExtractorPtr[T4], PT5 eowl.ExtractorPtr[T5], Res any](
	eng *eowl.Engine,
	h func(c *gin.Context, t1 PT1, t2 PT2, t3 PT3, t4 PT4, t5 PT5) (Res, error),
) gin.HandlerFunc {
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	eowl.Check[T4, PT4](eng)
	eowl.Check[T5, PT5](eng)
	return func(c *gin.Context) {
		gc := acquireGinCtx(c)
		_ = eowl.Run5(eng, gc, c, h)
		releaseGinCtx(gc)
	}
}

type ginCtx struct {
	c *gin.Context
}

var ginCtxPool = sync.Pool{
	New: func() any { return new(ginCtx) },
}

func acquireGinCtx(c *gin.Context) *ginCtx {
	gc := ginCtxPool.Get().(*ginCtx)
	gc.c = c
	return gc
}

func releaseGinCtx(gc *ginCtx) {
	gc.c = nil
	ginCtxPool.Put(gc)
}

func (g *ginCtx) BindPath(dst any) error {
	return g.c.ShouldBindUri(dst)
}

func (g *ginCtx) BindQuery(dst any) error {
	return g.c.ShouldBindWith(dst, binding.Query)
}

func (g *ginCtx) BindHeader(dst any) error {
	return g.c.ShouldBindHeader(dst)
}

func (g *ginCtx) BindJSON(dst any) error {
	req := g.c.Request
	if req == nil || req.Body == nil || req.Body == http.NoBody || req.ContentLength == 0 {
		return eowl.ErrEmptyBody
	}
	return g.c.ShouldBindJSON(dst)
}

func (g *ginCtx) BindForm(dst any) error {
	return g.c.ShouldBindWith(dst, binding.Form)
}

func (g *ginCtx) BindFile(dst any) error {
	return g.c.ShouldBindWith(dst, binding.FormMultipart)
}

func (g *ginCtx) Header(name string) string {
	return g.c.GetHeader(name)
}

func (g *ginCtx) Cookie(name string) (string, error) {
	return g.c.Cookie(name)
}

func (g *ginCtx) Get(key any) (any, bool) {
	if v, ok := g.c.Get(key); ok {
		return v, true
	}
	if v := g.c.Request.Context().Value(key); v != nil {
		return v, true
	}
	return nil, false
}

func (g *ginCtx) Set(key any, val any) {
	g.c.Set(key, val)
}

func (g *ginCtx) SetHeader(key, value string) {
	g.c.Header(key, value)
}

func (g *ginCtx) AddHeader(key, value string) {
	g.c.Writer.Header().Add(key, value)
}

func (g *ginCtx) WriteStatus(code int) {
	g.c.Status(code)
}

func (g *ginCtx) WriteBytes(code int, contentType string, data []byte) error {
	g.c.Data(code, contentType, data)
	return nil
}

func (g *ginCtx) WriteJSON(code int, v any) error {
	g.c.JSON(code, v)
	return nil
}

func (g *ginCtx) Redirect(code int, location string) error {
	g.c.Redirect(code, location)
	return nil
}

func (g *ginCtx) RenderHTML(code int, name string, data any) error {
	g.c.HTML(code, name, data)
	return nil
}

func (g *ginCtx) Abort() {
	g.c.Abort()
}

func (g *ginCtx) Native() any { return g.c }
