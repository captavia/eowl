package eowlhttp

import (
	"bytes"
	"context"
	"html/template"
	"net/http"
	"net/url"
	"sync"

	"github.com/captavia/eowl"
)

type config struct {
	paramFunc func(*http.Request, string) string
	tpl       *template.Template
	binder    Binder
}

// Option configures an eowlhttp wrapped handler.
type Option func(*config)

// WithParamFunc overrides path parameter lookup (defaults to Go 1.22+ (*http.Request).PathValue).
// Useful for third-party net/http routers such as chi, httprouter, or gorilla/mux.
func WithParamFunc(fn func(*http.Request, string) string) Option {
	return func(c *config) {
		if fn != nil {
			c.paramFunc = fn
		}
	}
}

// WithTemplate configures the HTML template set used by eowl.HTMLTemplate responses.
func WithTemplate(tpl *template.Template) Option {
	return func(c *config) {
		c.tpl = tpl
	}
}

// WithBinder overrides the default fast struct-tag binder used by eowlhttp.
func WithBinder(b Binder) Option {
	return func(c *config) {
		if b != nil {
			c.binder = b
		}
	}
}

func buildConfig(opts []Option) config {
	cfg := config{binder: defaultFastBinder}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

// Unwrap extracts the native (http.ResponseWriter, *http.Request) pair from eowl.Context.
func Unwrap(ctx eowl.Context) (http.ResponseWriter, *http.Request) {
	if ctx == nil {
		return nil, nil
	}
	if sc, ok := ctx.Native().(*stdCtx); ok {
		return sc.w, sc.r
	}
	return nil, nil
}

// Wrap0 wraps a zero-extractor net/http handler.
func Wrap0[Res any](
	eng *eowl.Engine,
	h func(w http.ResponseWriter, r *http.Request) (Res, error),
	opts ...Option,
) http.HandlerFunc {
	cfg := buildConfig(opts)
	maxMem := resolveMaxMemory(eng)
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := acquireStdCtx(w, r, cfg, maxMem)
		_ = eowl.Run0(eng, ctx, ctx, func(sc *stdCtx) (Res, error) {
			return h(sc.w, sc.r)
		})
		releaseStdCtx(ctx)
	}
}

// Wrap1 wraps a 1-extractor net/http handler.
func Wrap1[T1 any, PT1 eowl.ExtractorPtr[T1], Res any](
	eng *eowl.Engine,
	h func(w http.ResponseWriter, r *http.Request, t1 PT1) (Res, error),
	opts ...Option,
) http.HandlerFunc {
	cfg := buildConfig(opts)
	maxMem := resolveMaxMemory(eng)
	eowl.Check[T1, PT1](eng)
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := acquireStdCtx(w, r, cfg, maxMem)
		_ = eowl.Run1(eng, ctx, ctx, func(sc *stdCtx, t1 PT1) (Res, error) {
			return h(sc.w, sc.r, t1)
		})
		releaseStdCtx(ctx)
	}
}

// Wrap2 wraps a 2-extractor net/http handler.
func Wrap2[T1, T2 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], Res any](
	eng *eowl.Engine,
	h func(w http.ResponseWriter, r *http.Request, t1 PT1, t2 PT2) (Res, error),
	opts ...Option,
) http.HandlerFunc {
	cfg := buildConfig(opts)
	maxMem := resolveMaxMemory(eng)
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := acquireStdCtx(w, r, cfg, maxMem)
		_ = eowl.Run2(eng, ctx, ctx, func(sc *stdCtx, t1 PT1, t2 PT2) (Res, error) {
			return h(sc.w, sc.r, t1, t2)
		})
		releaseStdCtx(ctx)
	}
}

// Wrap3 wraps a 3-extractor net/http handler.
func Wrap3[T1, T2, T3 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], Res any](
	eng *eowl.Engine,
	h func(w http.ResponseWriter, r *http.Request, t1 PT1, t2 PT2, t3 PT3) (Res, error),
	opts ...Option,
) http.HandlerFunc {
	cfg := buildConfig(opts)
	maxMem := resolveMaxMemory(eng)
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := acquireStdCtx(w, r, cfg, maxMem)
		_ = eowl.Run3(eng, ctx, ctx, func(sc *stdCtx, t1 PT1, t2 PT2, t3 PT3) (Res, error) {
			return h(sc.w, sc.r, t1, t2, t3)
		})
		releaseStdCtx(ctx)
	}
}

// Wrap4 wraps a 4-extractor net/http handler.
func Wrap4[T1, T2, T3, T4 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], PT4 eowl.ExtractorPtr[T4], Res any](
	eng *eowl.Engine,
	h func(w http.ResponseWriter, r *http.Request, t1 PT1, t2 PT2, t3 PT3, t4 PT4) (Res, error),
	opts ...Option,
) http.HandlerFunc {
	cfg := buildConfig(opts)
	maxMem := resolveMaxMemory(eng)
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	eowl.Check[T4, PT4](eng)
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := acquireStdCtx(w, r, cfg, maxMem)
		_ = eowl.Run4(eng, ctx, ctx, func(sc *stdCtx, t1 PT1, t2 PT2, t3 PT3, t4 PT4) (Res, error) {
			return h(sc.w, sc.r, t1, t2, t3, t4)
		})
		releaseStdCtx(ctx)
	}
}

// Wrap5 wraps a 5-extractor net/http handler.
func Wrap5[T1, T2, T3, T4, T5 any, PT1 eowl.ExtractorPtr[T1], PT2 eowl.ExtractorPtr[T2], PT3 eowl.ExtractorPtr[T3], PT4 eowl.ExtractorPtr[T4], PT5 eowl.ExtractorPtr[T5], Res any](
	eng *eowl.Engine,
	h func(w http.ResponseWriter, r *http.Request, t1 PT1, t2 PT2, t3 PT3, t4 PT4, t5 PT5) (Res, error),
	opts ...Option,
) http.HandlerFunc {
	cfg := buildConfig(opts)
	maxMem := resolveMaxMemory(eng)
	eowl.Check[T1, PT1](eng)
	eowl.Check[T2, PT2](eng)
	eowl.Check[T3, PT3](eng)
	eowl.Check[T4, PT4](eng)
	eowl.Check[T5, PT5](eng)
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := acquireStdCtx(w, r, cfg, maxMem)
		_ = eowl.Run5(eng, ctx, ctx, func(sc *stdCtx, t1 PT1, t2 PT2, t3 PT3, t4 PT4, t5 PT5) (Res, error) {
			return h(sc.w, sc.r, t1, t2, t3, t4, t5)
		})
		releaseStdCtx(ctx)
	}
}

func resolveMaxMemory(eng *eowl.Engine) int64 {
	if eng != nil {
		return eng.MaxMemory()
	}
	return eowl.Default().MaxMemory()
}

type stdCtx struct {
	w           http.ResponseWriter
	r           *http.Request
	cfg         config
	maxMemory   int64
	queryCached url.Values
	kv          map[any]any
	wroteHeader bool
}

var stdCtxPool = sync.Pool{
	New: func() any { return new(stdCtx) },
}

func acquireStdCtx(w http.ResponseWriter, r *http.Request, cfg config, maxMemory int64) *stdCtx {
	c := stdCtxPool.Get().(*stdCtx)
	c.w = w
	c.r = r
	c.cfg = cfg
	c.maxMemory = maxMemory
	c.queryCached = nil
	c.kv = nil
	c.wroteHeader = false
	return c
}

func releaseStdCtx(c *stdCtx) {
	c.w = nil
	c.r = nil
	c.cfg = config{}
	c.queryCached = nil
	c.kv = nil
	stdCtxPool.Put(c)
}

func (c *stdCtx) BindPath(dst any) error {
	return c.cfg.binder.BindPath(c.r, c.cfg.paramFunc, dst)
}

func (c *stdCtx) BindQuery(dst any) error {
	if c.queryCached == nil {
		c.queryCached = c.r.URL.Query()
	}
	return c.cfg.binder.BindQuery(c.r, c.queryCached, dst)
}

func (c *stdCtx) BindHeader(dst any) error {
	return c.cfg.binder.BindHeader(c.r, dst)
}

func (c *stdCtx) BindJSON(dst any) error {
	return c.cfg.binder.BindJSON(c.r, dst)
}

func (c *stdCtx) BindForm(dst any) error {
	return c.cfg.binder.BindForm(c.r, c.maxMemory, dst)
}

func (c *stdCtx) BindFile(dst any) error {
	return c.cfg.binder.BindFile(c.r, c.maxMemory, dst)
}

func (c *stdCtx) Header(name string) string {
	return c.r.Header.Get(name)
}

func (c *stdCtx) Cookie(name string) (string, error) {
	ck, err := c.r.Cookie(name)
	if err != nil {
		return "", err
	}
	return ck.Value, nil
}

func (c *stdCtx) Get(key any) (any, bool) {
	if c.kv != nil {
		if v, ok := c.kv[key]; ok {
			return v, true
		}
	}
	if v := c.r.Context().Value(key); v != nil {
		return v, true
	}
	return nil, false
}

func (c *stdCtx) Set(key any, val any) {
	if c.kv == nil {
		c.kv = make(map[any]any, 4)
	}
	c.kv[key] = val
}

func (c *stdCtx) SetHeader(key, value string) {
	c.w.Header().Set(key, value)
}

func (c *stdCtx) AddHeader(key, value string) {
	c.w.Header().Add(key, value)
}

func (c *stdCtx) WriteStatus(code int) {
	if !c.wroteHeader {
		c.wroteHeader = true
		c.w.WriteHeader(code)
	}
}

func (c *stdCtx) WriteBytes(code int, contentType string, data []byte) error {
	if contentType != "" {
		c.w.Header().Set("Content-Type", contentType)
	}
	c.WriteStatus(code)
	if len(data) == 0 {
		return nil
	}
	_, err := c.w.Write(data)
	return err
}

func (c *stdCtx) Redirect(code int, location string) error {
	c.wroteHeader = true
	http.Redirect(c.w, c.r, location, code)
	return nil
}

func (c *stdCtx) RenderHTML(code int, name string, data any) error {
	if c.cfg.tpl == nil {
		return eowl.ErrNoTemplateRenderer
	}
	var buf bytes.Buffer
	if err := c.cfg.tpl.ExecuteTemplate(&buf, name, data); err != nil {
		return err
	}
	return c.WriteBytes(code, "text/html; charset=utf-8", buf.Bytes())
}

func (c *stdCtx) Abort() {}

func (c *stdCtx) Native() any { return c }

// unused import guard if context is ever needed in future
var _ = context.Background
