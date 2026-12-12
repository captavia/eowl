package eowlhertz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server/render"
	"github.com/cloudwego/hertz/pkg/common/config"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/route"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/testkit"
)

type hertzDriver struct{}

func (hertzDriver) NewRouter(t *testing.T, eng *eowl.Engine, tpl *template.Template) http.Handler {
	r := route.NewEngine(config.NewOptions(nil))
	r.SetHTMLTemplate(tpl)
	htmlRender := render.HTMLProduction{Template: tpl}

	r.Use(func(ctx context.Context, c *app.RequestContext) {
		c.HTMLRender = htmlRender
		if uid := string(c.GetHeader(testkit.HeaderNativeAuth)); uid != "" {
			if ks, ok := eng.AuthKey().(string); ok {
				c.Set(ks, testkit.UserClaims{UserID: uid})
			}
		} else if uid := string(c.GetHeader(testkit.HeaderCtxAuth)); uid != "" {
			ctx = testkit.WithAuthContext(ctx, eng.AuthKey(), uid)
		} else if len(c.GetHeader(testkit.HeaderWrongAuth)) > 0 {
			if ks, ok := eng.AuthKey().(string); ok {
				c.Set(ks, 12345)
			}
		}
		c.Next(ctx)
	})

	r.GET("/ping", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (map[string]string, error) {
		return map[string]string{"pong": "ok"}, nil
	}))
	r.POST("/items", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, j *eowl.JSON[testkit.CreateItemJSON]) (testkit.CreateItemJSON, error) {
		return j.Data, nil
	}))
	r.POST("/config", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, j *eowl.OptionalJSON[testkit.OptConfigJSON]) (testkit.OptConfigJSON, error) {
		return j.Data, nil
	}))
	r.GET("/items/:id", Wrap2(eng, func(ctx context.Context, c *app.RequestContext, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery]) (map[string]any, error) {
		limit := 0
		if q.Data.Limit != nil {
			limit = *q.Data.Limit
		}
		return map[string]any{
			"id":    p.Data.ID,
			"page":  q.Data.Page,
			"limit": limit,
			"tags":  q.Data.Tags,
			"year":  q.Data.Since.Year(),
		}, nil
	}))
	r.GET("/articles/:slug", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, p *eowl.Path[testkit.UriPath]) (map[string]string, error) {
		return map[string]string{"slug": p.Data.Slug}, nil
	}))
	r.GET("/trace/:id", Wrap3(eng, func(ctx context.Context, c *app.RequestContext, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "page": q.Data.Page, "req_id": h.Data.RequestID}, nil
	}))
	r.PUT("/items/:id", Wrap4(eng, func(ctx context.Context, c *app.RequestContext, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader], j *eowl.JSON[testkit.CreateItemJSON]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "page": q.Data.Page, "req_id": h.Data.RequestID, "name": j.Data.Name}, nil
	}))
	r.POST("/secure/:id", Wrap5(eng, func(ctx context.Context, c *app.RequestContext, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader], j *eowl.JSON[testkit.CreateItemJSON], a *eowl.Auth[testkit.UserClaims]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "user_id": a.Data.UserID}, nil
	}))
	r.POST("/form", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, f *eowl.Form[testkit.FormPayload]) (testkit.FormPayload, error) {
		return f.Data, nil
	}))
	r.POST("/upload", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, f *eowl.File[testkit.UploadPayload]) (map[string]string, error) {
		name, content, err := testkit.ReadUploadedFile(f.Data.File)
		if err != nil {
			return nil, err
		}
		return map[string]string{"note": f.Data.Note, "filename": name, "content": content}, nil
	}))
	r.GET("/html", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (*eowl.HTMLResponse, error) {
		return eowl.HTML("<h1>eowl</h1>"), nil
	}))
	r.GET("/template", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (*eowl.HTMLResponse, error) {
		return eowl.HTMLTemplate("greeting.html", map[string]string{"Name": "World"}), nil
	}))
	r.GET("/redirect", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (*eowl.RedirectResponse, error) {
		return eowl.Redirect("/target"), nil
	}))
	r.GET("/redirect-wrapped", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (string, error) {
		return "", fmt.Errorf("eowl: %w", eowl.RedirectStatus(http.StatusMovedPermanently, "/moved"))
	}))
	r.DELETE("/nocontent", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (*eowl.NoContentResponse, error) {
		return eowl.NoContent(), nil
	}))
	r.GET("/err/conflict", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (string, error) {
		return "", eowl.NewStatusError(http.StatusConflict, errors.New("conflict"))
	}))
	r.GET("/err/internal", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (string, error) {
		return "", errors.New("internal failure")
	}))
	r.POST("/json-string", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, j *eowl.JSON[string]) (string, error) {
		return j.Data, nil
	}))
	r.POST("/json-slice", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, j *eowl.JSON[[]int]) ([]int, error) {
		return j.Data, nil
	}))
	r.POST("/json-map", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, j *eowl.JSON[map[string]any]) (map[string]any, error) {
		return j.Data, nil
	}))
	r.GET("/state", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, st *eowl.State[*testkit.AppState]) (map[string]string, error) {
		return map[string]string{"app": st.Data.Name}, nil
	}))
	r.GET("/state-iface", Wrap1(eng, func(ctx context.Context, c *app.RequestContext, st *eowl.State[testkit.AppStateReader]) (map[string]string, error) {
		return map[string]string{"app": st.Data.AppName()}, nil
	}))

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var utBody *ut.Body
		if req.Body != nil {
			b, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatalf("read test body: %v", err)
			}
			if len(b) > 0 {
				utBody = &ut.Body{Body: bytes.NewReader(b), Len: len(b)}
			}
		}

		var headers []ut.Header
		for k, vals := range req.Header {
			for _, v := range vals {
				headers = append(headers, ut.Header{Key: k, Value: v})
			}
		}

		rec := ut.PerformRequest(r, req.Method, req.URL.RequestURI(), utBody, headers...)
		resp := rec.Result()
		resp.Header.VisitAll(func(k, v []byte) {
			w.Header().Add(string(k), string(v))
		})
		w.WriteHeader(resp.StatusCode())
		_, _ = w.Write(resp.Body())
	})
}

func TestConformanceHertz(t *testing.T) {
	testkit.RunConformanceSuite(t, hertzDriver{})
}

type hertzUnwrapResponder struct {
	onOK func(ctx eowl.Context)
}

func (r *hertzUnwrapResponder) RespondOK(ctx eowl.Context, data any) error {
	r.onOK(ctx)
	return (&eowl.DefaultResponder{}).RespondOK(ctx, data)
}

func (r *hertzUnwrapResponder) RespondError(ctx eowl.Context, err error) error {
	return (&eowl.DefaultResponder{}).RespondError(ctx, err)
}

func TestUnwrapHertz(t *testing.T) {
	var unwrappedOK bool
	eng := eowl.New(eowl.WithResponder(&hertzUnwrapResponder{
		onOK: func(ctx eowl.Context) {
			stdCtx, rc := Unwrap(ctx)
			unwrappedOK = stdCtx != nil && rc != nil && string(rc.Path()) == "/unwrap"
		},
	}))
	r := route.NewEngine(config.NewOptions(nil))
	r.GET("/unwrap", Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (string, error) {
		return "ok", nil
	}))
	rec := ut.PerformRequest(r, http.MethodGet, "/unwrap", nil)
	if rec.Result().StatusCode() != http.StatusOK || !unwrappedOK {
		t.Fatalf("expected eowlhertz.Unwrap to succeed, code=%d unwrappedOK=%v", rec.Result().StatusCode(), unwrappedOK)
	}
}

func TestHertzPrecheckPanic(t *testing.T) {
	type Req struct{ A int }
	t.Run("pointer JSON panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Wrap1 with JSON[*Req] to panic at registration")
			}
		}()
		_ = Wrap1(eowl.New(), func(ctx context.Context, c *app.RequestContext, j *eowl.JSON[*Req]) (int, error) {
			return 0, nil
		})
	})

	t.Run("unconfigured State panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Wrap1 with unconfigured State to panic at registration")
			}
		}()
		_ = Wrap1(eowl.New(), func(ctx context.Context, c *app.RequestContext, st *eowl.State[*testkit.AppState]) (int, error) {
			return 0, nil
		})
	})
}

func TestHertzAbortStopsDownstreamHandlers(t *testing.T) {
	eng := eowl.New(eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
		auth := ctx.Header("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") || len(auth) <= len("Bearer ") {
			return nil, eowl.ErrUnauthorized
		}
		return testkit.UserClaims{UserID: strings.TrimPrefix(auth, "Bearer ")}, nil
	}))

	var downstreamCalls atomic.Int32
	r := route.NewEngine(config.NewOptions(nil))
	r.POST("/chain",
		Wrap2(eng, func(ctx context.Context, c *app.RequestContext, a *eowl.Auth[testkit.UserClaims], j *eowl.JSON[testkit.CreateItemJSON]) (string, error) {
			switch j.Data.Name {
			case "fail":
				return "", eowl.NewStatusError(http.StatusConflict, errors.New("conflict"))
			case "redir":
				return "", fmt.Errorf("redirect: %w", eowl.Redirect("/login"))
			default:
				return a.Data.UserID, nil
			}
		}),
		func(ctx context.Context, c *app.RequestContext) {
			downstreamCalls.Add(1)
		},
	)

	doPost := func(auth, body string) *ut.ResponseRecorder {
		headers := []ut.Header{{Key: "Content-Type", Value: "application/json"}}
		if auth != "" {
			headers = append(headers, ut.Header{Key: "Authorization", Value: auth})
		}
		b := []byte(body)
		return ut.PerformRequest(r, http.MethodPost, "/chain", &ut.Body{Body: bytes.NewReader(b), Len: len(b)}, headers...)
	}

	if resp := doPost("", `{"name":"ok"}`).Result(); resp.StatusCode() != http.StatusUnauthorized || downstreamCalls.Load() != 0 {
		t.Fatalf("auth fail: expected 401 and downstreamCalls=0, got code=%d calls=%d", resp.StatusCode(), downstreamCalls.Load())
	}
	if resp := doPost("Bearer u1", `{"name":""}`).Result(); resp.StatusCode() != http.StatusBadRequest || downstreamCalls.Load() != 0 {
		t.Fatalf("validation fail: expected 400 and downstreamCalls=0, got code=%d calls=%d", resp.StatusCode(), downstreamCalls.Load())
	}
	if resp := doPost("Bearer u1", `{"name":"fail"}`).Result(); resp.StatusCode() != http.StatusConflict || downstreamCalls.Load() != 0 {
		t.Fatalf("business error: expected 409 and downstreamCalls=0, got code=%d calls=%d", resp.StatusCode(), downstreamCalls.Load())
	}
	if resp := doPost("Bearer u1", `{"name":"redir"}`).Result(); resp.StatusCode() != http.StatusFound || string(resp.Header.Peek("Location")) != "/login" || downstreamCalls.Load() != 0 {
		t.Fatalf("custom response error: expected 302 /login and downstreamCalls=0, got code=%d loc=%q calls=%d", resp.StatusCode(), resp.Header.Peek("Location"), downstreamCalls.Load())
	}

	if resp := doPost("Bearer u1", `{"name":"ok"}`).Result(); resp.StatusCode() != http.StatusOK || downstreamCalls.Load() != 1 {
		t.Fatalf("success path: expected 200 and downstreamCalls=1, got code=%d calls=%d", resp.StatusCode(), downstreamCalls.Load())
	}
}

func TestHertzNonStringAuthKeyContextIsolation(t *testing.T) {
	var calls atomic.Int32
	eng := eowl.New(
		eowl.WithAuthKey(testkit.ContextKey{}),
		eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
			calls.Add(1)
			auth := ctx.Header("Authorization")
			if !strings.HasPrefix(auth, "Bearer ") || len(auth) <= len("Bearer ") {
				return nil, eowl.ErrUnauthorized
			}
			return testkit.UserClaims{UserID: strings.TrimPrefix(auth, "Bearer ")}, nil
		}),
	)

	r := route.NewEngine(config.NewOptions(nil))
	r.GET("/auth", Wrap2(eng, func(ctx context.Context, c *app.RequestContext, a1, a2 *eowl.Auth[testkit.UserClaims]) (string, error) {
		v, _ := ctx.Value(testkit.ContextKey{}).(testkit.UserClaims)
		if v != a1.Data {
			return "", errors.New("missing non-string auth key in handler context.Context")
		}
		return a1.Data.UserID + ":" + a2.Data.UserID, nil
	}))

	recOK := ut.PerformRequest(r, http.MethodGet, "/auth", nil, ut.Header{Key: "Authorization", Value: "Bearer u-ctx"})
	respOK := recOK.Result()
	if respOK.StatusCode() != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("expected 200 and authCalls=1, got code=%d calls=%d body=%s", respOK.StatusCode(), calls.Load(), respOK.Body())
	}

	recUnauth := ut.PerformRequest(r, http.MethodGet, "/auth", nil)
	respUnauth := recUnauth.Result()
	if respUnauth.StatusCode() != http.StatusUnauthorized || calls.Load() != 2 {
		t.Fatalf("expected 401 without token and authCalls=2, got code=%d calls=%d", respUnauth.StatusCode(), calls.Load())
	}
}

func TestHertzConcurrentPoolIsolation(t *testing.T) {
	eng := eowl.New(eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
		auth := ctx.Header("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") || len(auth) <= len("Bearer ") {
			return nil, eowl.ErrUnauthorized
		}
		tok := strings.TrimPrefix(auth, "Bearer ")
		if tok == "forbidden" {
			return nil, eowl.NewStatusError(http.StatusForbidden, errors.New("forbidden"))
		}
		return testkit.UserClaims{UserID: tok}, nil
	}))

	r := route.NewEngine(config.NewOptions(nil))
	r.POST("/secure/:id", Wrap5(eng, func(
		ctx context.Context,
		c *app.RequestContext,
		p *eowl.Path[testkit.ItemPath],
		q *eowl.Query[testkit.SearchQuery],
		h *eowl.Header[testkit.TraceHeader],
		j *eowl.JSON[testkit.CreateItemJSON],
		a *eowl.Auth[testkit.UserClaims],
	) (map[string]any, error) {
		return map[string]any{
			"id":      p.Data.ID,
			"page":    q.Data.Page,
			"req_id":  h.Data.RequestID,
			"name":    j.Data.Name,
			"user_id": a.Data.UserID,
		}, nil
	}))

	const workers = 24
	const iters = 25
	var wg sync.WaitGroup
	errCh := make(chan string, workers*iters)

	for g := 0; g < workers; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				wantID := fmt.Sprintf("id-%d-%d", gid, i)
				wantReqID := "rid-" + wantID
				wantName := fmt.Sprintf("item-%d-%d", gid, i)
				wantUser := fmt.Sprintf("u-%d-%d", gid, i)
				body := fmt.Sprintf(`{"name":%q,"count":%d}`, wantName, i+1)

				var authHdr string
				wantCode := http.StatusOK
				switch i % 6 {
				case 0:
					wantCode = http.StatusUnauthorized
				case 1:
					authHdr = "Bearer forbidden"
					wantCode = http.StatusForbidden
				case 2:
					authHdr = "Bearer " + wantUser
					body = `{bad`
					wantCode = http.StatusBadRequest
				default:
					authHdr = "Bearer " + wantUser
				}

				headers := []ut.Header{
					{Key: "Content-Type", Value: "application/json"},
					{Key: "X-Request-Id", Value: wantReqID},
				}
				if authHdr != "" {
					headers = append(headers, ut.Header{Key: "Authorization", Value: authHdr})
				}
				b := []byte(body)
				rec := ut.PerformRequest(r, http.MethodPost, "/secure/"+wantID+"?page=2", &ut.Body{Body: bytes.NewReader(b), Len: len(b)}, headers...)
				resp := rec.Result()

				if resp.StatusCode() != wantCode {
					errCh <- fmt.Sprintf("g=%d i=%d: expected %d, got %d body=%s", gid, i, wantCode, resp.StatusCode(), resp.Body())
					continue
				}
				if wantCode == http.StatusOK {
					var out map[string]any
					if err := json.Unmarshal(resp.Body(), &out); err != nil {
						errCh <- fmt.Sprintf("g=%d i=%d: decode failed: %v", gid, i, err)
						continue
					}
					if out["id"] != wantID || out["req_id"] != wantReqID || out["name"] != wantName || out["user_id"] != wantUser {
						errCh <- fmt.Sprintf("g=%d i=%d: cross-talk got=%v wantID=%s wantReqID=%s wantName=%s wantUser=%s", gid, i, out, wantID, wantReqID, wantName, wantUser)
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
