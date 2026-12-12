package eowlecho

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/testkit"
)

type tplRenderer struct {
	tpl *template.Template
}

func (r *tplRenderer) Render(w io.Writer, name string, data any, _ echo.Context) error {
	return r.tpl.ExecuteTemplate(w, name, data)
}

type echoDriver struct{}

func (echoDriver) NewRouter(t *testing.T, eng *eowl.Engine, tpl *template.Template) http.Handler {
	e := echo.New()
	e.Renderer = &tplRenderer{tpl: tpl}

	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			req := c.Request()
			if uid := req.Header.Get(testkit.HeaderNativeAuth); uid != "" {
				if ks, ok := eng.AuthKey().(string); ok {
					c.Set(ks, testkit.UserClaims{UserID: uid})
				}
			} else if uid := req.Header.Get(testkit.HeaderCtxAuth); uid != "" {
				c.SetRequest(req.WithContext(testkit.WithAuthContext(req.Context(), eng.AuthKey(), uid)))
			} else if req.Header.Get(testkit.HeaderWrongAuth) != "" {
				if ks, ok := eng.AuthKey().(string); ok {
					c.Set(ks, 12345)
				}
			}
			return next(c)
		}
	})

	e.GET("/ping", Wrap0(eng, func(c echo.Context) (map[string]string, error) {
		return map[string]string{"pong": "ok"}, nil
	}))
	e.POST("/items", Wrap1(eng, func(c echo.Context, j *eowl.JSON[testkit.CreateItemJSON]) (testkit.CreateItemJSON, error) {
		return j.Data, nil
	}))
	e.POST("/config", Wrap1(eng, func(c echo.Context, j *eowl.OptionalJSON[testkit.OptConfigJSON]) (testkit.OptConfigJSON, error) {
		return j.Data, nil
	}))
	e.GET("/items/:id", Wrap2(eng, func(c echo.Context, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery]) (map[string]any, error) {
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
	e.GET("/articles/:slug", Wrap1(eng, func(c echo.Context, p *eowl.Path[testkit.UriPath]) (map[string]string, error) {
		return map[string]string{"slug": p.Data.Slug}, nil
	}))
	e.GET("/trace/:id", Wrap3(eng, func(c echo.Context, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "page": q.Data.Page, "req_id": h.Data.RequestID}, nil
	}))
	e.PUT("/items/:id", Wrap4(eng, func(c echo.Context, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader], j *eowl.JSON[testkit.CreateItemJSON]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "page": q.Data.Page, "req_id": h.Data.RequestID, "name": j.Data.Name}, nil
	}))
	e.POST("/secure/:id", Wrap5(eng, func(c echo.Context, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader], j *eowl.JSON[testkit.CreateItemJSON], a *eowl.Auth[testkit.UserClaims]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "user_id": a.Data.UserID}, nil
	}))
	e.POST("/form", Wrap1(eng, func(c echo.Context, f *eowl.Form[testkit.FormPayload]) (testkit.FormPayload, error) {
		return f.Data, nil
	}))
	e.POST("/upload", Wrap1(eng, func(c echo.Context, f *eowl.File[testkit.UploadPayload]) (map[string]string, error) {
		name, content, err := testkit.ReadUploadedFile(f.Data.File)
		if err != nil {
			return nil, err
		}
		return map[string]string{"note": f.Data.Note, "filename": name, "content": content}, nil
	}))
	e.GET("/html", Wrap0(eng, func(c echo.Context) (*eowl.HTMLResponse, error) {
		return eowl.HTML("<h1>eowl</h1>"), nil
	}))
	e.GET("/template", Wrap0(eng, func(c echo.Context) (*eowl.HTMLResponse, error) {
		return eowl.HTMLTemplate("greeting.html", map[string]string{"Name": "World"}), nil
	}))
	e.GET("/redirect", Wrap0(eng, func(c echo.Context) (*eowl.RedirectResponse, error) {
		return eowl.Redirect("/target"), nil
	}))
	e.GET("/redirect-wrapped", Wrap0(eng, func(c echo.Context) (string, error) {
		return "", fmt.Errorf("eowl: %w", eowl.RedirectStatus(http.StatusMovedPermanently, "/moved"))
	}))
	e.DELETE("/nocontent", Wrap0(eng, func(c echo.Context) (*eowl.NoContentResponse, error) {
		return eowl.NoContent(), nil
	}))
	e.GET("/err/conflict", Wrap0(eng, func(c echo.Context) (string, error) {
		return "", eowl.NewStatusError(http.StatusConflict, errors.New("conflict"))
	}))
	e.GET("/err/internal", Wrap0(eng, func(c echo.Context) (string, error) {
		return "", errors.New("internal failure")
	}))
	e.POST("/json-string", Wrap1(eng, func(c echo.Context, j *eowl.JSON[string]) (string, error) {
		return j.Data, nil
	}))
	e.POST("/json-slice", Wrap1(eng, func(c echo.Context, j *eowl.JSON[[]int]) ([]int, error) {
		return j.Data, nil
	}))
	e.POST("/json-map", Wrap1(eng, func(c echo.Context, j *eowl.JSON[map[string]any]) (map[string]any, error) {
		return j.Data, nil
	}))
	e.GET("/state", Wrap1(eng, func(c echo.Context, st *eowl.State[*testkit.AppState]) (map[string]string, error) {
		return map[string]string{"app": st.Data.Name}, nil
	}))
	e.GET("/state-iface", Wrap1(eng, func(c echo.Context, st *eowl.State[testkit.AppStateReader]) (map[string]string, error) {
		return map[string]string{"app": st.Data.AppName()}, nil
	}))

	return e
}

func TestConformanceEcho(t *testing.T) {
	testkit.RunConformanceSuite(t, echoDriver{})
}

type echoUnwrapResponder struct {
	onOK func(ctx eowl.Context)
}

func (r *echoUnwrapResponder) RespondOK(ctx eowl.Context, data any) error {
	r.onOK(ctx)
	return (&eowl.DefaultResponder{}).RespondOK(ctx, data)
}

func (r *echoUnwrapResponder) RespondError(ctx eowl.Context, err error) error {
	return (&eowl.DefaultResponder{}).RespondError(ctx, err)
}

func TestUnwrapEcho(t *testing.T) {
	var unwrappedOK bool
	eng := eowl.New(eowl.WithResponder(&echoUnwrapResponder{
		onOK: func(ctx eowl.Context) {
			ec := Unwrap(ctx)
			unwrappedOK = ec != nil && ec.Request().URL.Path == "/unwrap"
		},
	}))
	e := echo.New()
	e.GET("/unwrap", Wrap0(eng, func(c echo.Context) (string, error) {
		return "ok", nil
	}))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/unwrap", nil))
	if rec.Code != http.StatusOK || !unwrappedOK {
		t.Fatalf("expected eowlecho.Unwrap to succeed, code=%d unwrappedOK=%v", rec.Code, unwrappedOK)
	}
}

func TestEchoPrecheckPanic(t *testing.T) {
	type Req struct{ A int }
	t.Run("pointer JSON panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Wrap1 with JSON[*Req] to panic at registration")
			}
		}()
		_ = Wrap1(eowl.New(), func(c echo.Context, j *eowl.JSON[*Req]) (int, error) {
			return 0, nil
		})
	})

	t.Run("unconfigured State panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Wrap1 with unconfigured State to panic at registration")
			}
		}()
		_ = Wrap1(eowl.New(), func(c echo.Context, st *eowl.State[*testkit.AppState]) (int, error) {
			return 0, nil
		})
	})
}

type echoFieldValidator struct{}

func (echoFieldValidator) Validate(v any) error {
	switch x := v.(type) {
	case *testkit.UriPath:
		if x.Slug == "reserved" {
			return errors.New("slug is reserved")
		}
	case *testkit.CreateItemJSON:
		if x.Name == "blocked" {
			return errors.New("name is blocked")
		}
	}
	return nil
}

func TestEchoValidatorBlocksInvalidInput(t *testing.T) {
	e := echo.New()
	e.Validator = echoFieldValidator{}

	var handlerCalled atomic.Bool
	e.POST("/items/:slug", Wrap2(eowl.New(), func(c echo.Context, p *eowl.Path[testkit.UriPath], j *eowl.JSON[testkit.CreateItemJSON]) (map[string]string, error) {
		handlerCalled.Store(true)
		return map[string]string{"slug": p.Data.Slug, "name": j.Data.Name}, nil
	}))

	post := func(target, body string) *httptest.ResponseRecorder {
		handlerCalled.Store(false)
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	if rec := post("/items/reserved", `{"name":"ok"}`); rec.Code != http.StatusBadRequest || handlerCalled.Load() {
		t.Fatalf("path validator reject: expected 400 and handlerCalled=false, got code=%d called=%v", rec.Code, handlerCalled.Load())
	}
	if rec := post("/items/good", `{"name":"blocked"}`); rec.Code != http.StatusBadRequest || handlerCalled.Load() {
		t.Fatalf("json validator reject: expected 400 and handlerCalled=false, got code=%d called=%v", rec.Code, handlerCalled.Load())
	}
	if rec := post("/items/good", `{"name":"ok"}`); rec.Code != http.StatusOK || !handlerCalled.Load() {
		t.Fatalf("valid input: expected 200 and handlerCalled=true, got code=%d called=%v", rec.Code, handlerCalled.Load())
	}
}

type echoUnknownLenReader struct{ io.Reader }

func TestEchoNonStringAuthKeyAndChunkedJSON(t *testing.T) {
	t.Run("non-string key Set and Get isolates across requests", func(t *testing.T) {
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
		e := echo.New()
		e.GET("/auth", Wrap2(eng, func(c echo.Context, a1, a2 *eowl.Auth[testkit.UserClaims]) (string, error) {
			v, _ := c.Request().Context().Value(testkit.ContextKey{}).(testkit.UserClaims)
			if v != a1.Data {
				return "", errors.New("missing non-string auth key in request context")
			}
			return a1.Data.UserID + ":" + a2.Data.UserID, nil
		}))

		reqOK := httptest.NewRequest(http.MethodGet, "/auth", nil)
		reqOK.Header.Set("Authorization", "Bearer u-ctx")
		recOK := httptest.NewRecorder()
		e.ServeHTTP(recOK, reqOK)
		if recOK.Code != http.StatusOK || calls.Load() != 1 {
			t.Fatalf("expected 200 and authCalls=1, got code=%d calls=%d body=%s", recOK.Code, calls.Load(), recOK.Body.String())
		}

		recUnauth := httptest.NewRecorder()
		e.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, "/auth", nil))
		if recUnauth.Code != http.StatusUnauthorized || calls.Load() != 2 {
			t.Fatalf("expected 401 without token and authCalls=2, got code=%d calls=%d", recUnauth.Code, calls.Load())
		}
	})

	t.Run("chunked JSON and OptionalJSON", func(t *testing.T) {
		e := echo.New()
		eng := eowl.New()
		e.POST("/items", Wrap1(eng, func(c echo.Context, j *eowl.JSON[testkit.OptConfigJSON]) (testkit.OptConfigJSON, error) {
			return j.Data, nil
		}))
		e.POST("/config", Wrap1(eng, func(c echo.Context, j *eowl.OptionalJSON[testkit.OptConfigJSON]) (testkit.OptConfigJSON, error) {
			return j.Data, nil
		}))

		newChunkedReq := func(target, body string) *http.Request {
			req := httptest.NewRequest(http.MethodPost, target, echoUnknownLenReader{strings.NewReader(body)})
			req.Header.Set("Content-Type", "application/json")
			req.ContentLength = -1
			return req
		}

		recEmptyJSON := httptest.NewRecorder()
		e.ServeHTTP(recEmptyJSON, newChunkedReq("/items", ""))
		if recEmptyJSON.Code != http.StatusBadRequest || !strings.Contains(recEmptyJSON.Body.String(), eowl.ErrEmptyBody.Error()) {
			t.Fatalf("chunked empty JSON: expected 400 containing %q, got %d: %s", eowl.ErrEmptyBody.Error(), recEmptyJSON.Code, recEmptyJSON.Body.String())
		}

		recOptEmpty := httptest.NewRecorder()
		e.ServeHTTP(recOptEmpty, newChunkedReq("/config", ""))
		if recOptEmpty.Code != http.StatusOK {
			t.Fatalf("chunked empty OptionalJSON: expected 200, got %d: %s", recOptEmpty.Code, recOptEmpty.Body.String())
		}
		var cfg testkit.OptConfigJSON
		if err := json.Unmarshal(recOptEmpty.Body.Bytes(), &cfg); err != nil || cfg.Theme != "light" {
			t.Fatalf("chunked empty OptionalJSON: expected theme=light, got %+v err=%v", cfg, err)
		}

		recOptBad := httptest.NewRecorder()
		e.ServeHTTP(recOptBad, newChunkedReq("/config", "{bad"))
		if recOptBad.Code != http.StatusBadRequest {
			t.Fatalf("chunked malformed OptionalJSON: expected 400, got %d: %s", recOptBad.Code, recOptBad.Body.String())
		}
	})
}

func TestEchoConcurrentPoolAndBinderIsolation(t *testing.T) {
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

	e := echo.New()
	e.POST("/secure/:id", Wrap5(eng, func(
		c echo.Context,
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

				req := httptest.NewRequest(http.MethodPost, "/secure/"+wantID+"?page=2", strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Request-Id", wantReqID)
				if authHdr != "" {
					req.Header.Set("Authorization", authHdr)
				}
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)

				if rec.Code != wantCode {
					errCh <- fmt.Sprintf("g=%d i=%d: expected %d, got %d body=%s", gid, i, wantCode, rec.Code, rec.Body.String())
					continue
				}
				if wantCode == http.StatusOK {
					var out map[string]any
					if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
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
