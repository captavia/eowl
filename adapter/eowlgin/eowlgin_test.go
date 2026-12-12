package eowlgin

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

	"github.com/gin-gonic/gin"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/testkit"
)

type ginDriver struct{}

func (ginDriver) NewRouter(t *testing.T, eng *eowl.Engine, tpl *template.Template) http.Handler {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.SetHTMLTemplate(tpl)

	r.Use(func(c *gin.Context) {
		if uid := c.GetHeader(testkit.HeaderNativeAuth); uid != "" {
			c.Set(eng.AuthKey(), testkit.UserClaims{UserID: uid})
		} else if uid := c.GetHeader(testkit.HeaderCtxAuth); uid != "" {
			c.Request = c.Request.WithContext(testkit.WithAuthContext(c.Request.Context(), eng.AuthKey(), uid))
		} else if c.GetHeader(testkit.HeaderWrongAuth) != "" {
			c.Set(eng.AuthKey(), 12345)
		}
		c.Next()
	})

	r.GET("/ping", Wrap0(eng, func(c *gin.Context) (map[string]string, error) {
		return map[string]string{"pong": "ok"}, nil
	}))
	r.POST("/items", Wrap1(eng, func(c *gin.Context, j *eowl.JSON[testkit.CreateItemJSON]) (testkit.CreateItemJSON, error) {
		return j.Data, nil
	}))
	r.POST("/config", Wrap1(eng, func(c *gin.Context, j *eowl.OptionalJSON[testkit.OptConfigJSON]) (testkit.OptConfigJSON, error) {
		return j.Data, nil
	}))
	r.GET("/items/:id", Wrap2(eng, func(c *gin.Context, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery]) (map[string]any, error) {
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
	r.GET("/articles/:slug", Wrap1(eng, func(c *gin.Context, p *eowl.Path[testkit.UriPath]) (map[string]string, error) {
		return map[string]string{"slug": p.Data.Slug}, nil
	}))
	r.GET("/trace/:id", Wrap3(eng, func(c *gin.Context, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "page": q.Data.Page, "req_id": h.Data.RequestID}, nil
	}))
	r.PUT("/items/:id", Wrap4(eng, func(c *gin.Context, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader], j *eowl.JSON[testkit.CreateItemJSON]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "page": q.Data.Page, "req_id": h.Data.RequestID, "name": j.Data.Name}, nil
	}))
	r.POST("/secure/:id", Wrap5(eng, func(c *gin.Context, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader], j *eowl.JSON[testkit.CreateItemJSON], a *eowl.Auth[testkit.UserClaims]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "user_id": a.Data.UserID}, nil
	}))
	r.POST("/form", Wrap1(eng, func(c *gin.Context, f *eowl.Form[testkit.FormPayload]) (testkit.FormPayload, error) {
		return f.Data, nil
	}))
	r.POST("/upload", Wrap1(eng, func(c *gin.Context, f *eowl.File[testkit.UploadPayload]) (map[string]string, error) {
		name, content, err := testkit.ReadUploadedFile(f.Data.File)
		if err != nil {
			return nil, err
		}
		return map[string]string{"note": f.Data.Note, "filename": name, "content": content}, nil
	}))
	r.GET("/html", Wrap0(eng, func(c *gin.Context) (*eowl.HTMLResponse, error) {
		return eowl.HTML("<h1>eowl</h1>"), nil
	}))
	r.GET("/template", Wrap0(eng, func(c *gin.Context) (*eowl.HTMLResponse, error) {
		return eowl.HTMLTemplate("greeting.html", map[string]string{"Name": "World"}), nil
	}))
	r.GET("/redirect", Wrap0(eng, func(c *gin.Context) (*eowl.RedirectResponse, error) {
		return eowl.Redirect("/target"), nil
	}))
	r.GET("/redirect-wrapped", Wrap0(eng, func(c *gin.Context) (string, error) {
		return "", fmt.Errorf("eowl: %w", eowl.RedirectStatus(http.StatusMovedPermanently, "/moved"))
	}))
	r.DELETE("/nocontent", Wrap0(eng, func(c *gin.Context) (*eowl.NoContentResponse, error) {
		return eowl.NoContent(), nil
	}))
	r.GET("/err/conflict", Wrap0(eng, func(c *gin.Context) (string, error) {
		return "", eowl.NewStatusError(http.StatusConflict, errors.New("conflict"))
	}))
	r.GET("/err/internal", Wrap0(eng, func(c *gin.Context) (string, error) {
		return "", errors.New("internal failure")
	}))
	r.POST("/json-string", Wrap1(eng, func(c *gin.Context, j *eowl.JSON[string]) (string, error) {
		return j.Data, nil
	}))
	r.POST("/json-slice", Wrap1(eng, func(c *gin.Context, j *eowl.JSON[[]int]) ([]int, error) {
		return j.Data, nil
	}))
	r.POST("/json-map", Wrap1(eng, func(c *gin.Context, j *eowl.JSON[map[string]any]) (map[string]any, error) {
		return j.Data, nil
	}))
	r.GET("/state", Wrap1(eng, func(c *gin.Context, st *eowl.State[*testkit.AppState]) (map[string]string, error) {
		return map[string]string{"app": st.Data.Name}, nil
	}))
	r.GET("/state-iface", Wrap1(eng, func(c *gin.Context, st *eowl.State[testkit.AppStateReader]) (map[string]string, error) {
		return map[string]string{"app": st.Data.AppName()}, nil
	}))

	return r
}

func TestConformanceGin(t *testing.T) {
	testkit.RunConformanceSuite(t, ginDriver{})
}

type ginUnwrapResponder struct {
	onOK func(ctx eowl.Context)
}

func (r *ginUnwrapResponder) RespondOK(ctx eowl.Context, data any) error {
	r.onOK(ctx)
	return (&eowl.DefaultResponder{}).RespondOK(ctx, data)
}

func (r *ginUnwrapResponder) RespondError(ctx eowl.Context, err error) error {
	return (&eowl.DefaultResponder{}).RespondError(ctx, err)
}

func TestUnwrapGin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var unwrappedOK bool
	eng := eowl.New(eowl.WithResponder(&ginUnwrapResponder{
		onOK: func(ctx eowl.Context) {
			gc := Unwrap(ctx)
			unwrappedOK = gc != nil && gc.Request.URL.Path == "/unwrap"
		},
	}))
	r := gin.New()
	r.GET("/unwrap", Wrap0(eng, func(c *gin.Context) (string, error) {
		return "ok", nil
	}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/unwrap", nil))
	if rec.Code != http.StatusOK || !unwrappedOK {
		t.Fatalf("expected eowlgin.Unwrap to succeed, code=%d unwrappedOK=%v", rec.Code, unwrappedOK)
	}
}

func TestGinPrecheckPanic(t *testing.T) {
	type Req struct{ A int }
	t.Run("pointer JSON panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Wrap1 with JSON[*Req] to panic at registration")
			}
		}()
		_ = Wrap1(eowl.New(), func(c *gin.Context, j *eowl.JSON[*Req]) (int, error) {
			return 0, nil
		})
	})

	t.Run("unconfigured State panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Wrap1 with unconfigured State to panic at registration")
			}
		}()
		_ = Wrap1(eowl.New(), func(c *gin.Context, st *eowl.State[*testkit.AppState]) (int, error) {
			return 0, nil
		})
	})
}

func TestGinAbortStopsDownstreamHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)

	eng := eowl.New(eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
		auth := ctx.Header("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") || len(auth) <= len("Bearer ") {
			return nil, eowl.ErrUnauthorized
		}
		return testkit.UserClaims{UserID: strings.TrimPrefix(auth, "Bearer ")}, nil
	}))

	var downstreamCalls atomic.Int32
	r := gin.New()
	r.POST("/chain",
		Wrap2(eng, func(c *gin.Context, a *eowl.Auth[testkit.UserClaims], j *eowl.JSON[testkit.CreateItemJSON]) (string, error) {
			switch j.Data.Name {
			case "fail":
				return "", eowl.NewStatusError(http.StatusConflict, errors.New("conflict"))
			case "redir":
				return "", eowl.Redirect("/login")
			default:
				return a.Data.UserID, nil
			}
		}),
		func(c *gin.Context) {
			downstreamCalls.Add(1)
		},
	)

	doPost := func(auth, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/chain", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	if rec := doPost("", `{"name":"ok"}`); rec.Code != http.StatusUnauthorized || downstreamCalls.Load() != 0 {
		t.Fatalf("auth fail: expected 401 and downstreamCalls=0, got code=%d calls=%d", rec.Code, downstreamCalls.Load())
	}
	if rec := doPost("Bearer u1", `{"name":""}`); rec.Code != http.StatusBadRequest || downstreamCalls.Load() != 0 {
		t.Fatalf("validation fail: expected 400 and downstreamCalls=0, got code=%d calls=%d", rec.Code, downstreamCalls.Load())
	}
	if rec := doPost("Bearer u1", `{"name":"fail"}`); rec.Code != http.StatusConflict || downstreamCalls.Load() != 0 {
		t.Fatalf("business error: expected 409 and downstreamCalls=0, got code=%d calls=%d", rec.Code, downstreamCalls.Load())
	}
	if rec := doPost("Bearer u1", `{"name":"redir"}`); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login" || downstreamCalls.Load() != 0 {
		t.Fatalf("custom response error: expected 302 /login and downstreamCalls=0, got code=%d loc=%q calls=%d", rec.Code, rec.Header().Get("Location"), downstreamCalls.Load())
	}

	if rec := doPost("Bearer u1", `{"name":"ok"}`); rec.Code != http.StatusOK || downstreamCalls.Load() != 1 {
		t.Fatalf("success path: expected 200 and downstreamCalls=1, got code=%d calls=%d", rec.Code, downstreamCalls.Load())
	}
}

type unknownLenReader struct{ io.Reader }

func TestGinChunkedJSONAndOptionalJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	eng := eowl.New()
	r := gin.New()
	r.POST("/items", Wrap1(eng, func(c *gin.Context, j *eowl.JSON[testkit.OptConfigJSON]) (testkit.OptConfigJSON, error) {
		return j.Data, nil
	}))
	r.POST("/config", Wrap1(eng, func(c *gin.Context, j *eowl.OptionalJSON[testkit.OptConfigJSON]) (testkit.OptConfigJSON, error) {
		return j.Data, nil
	}))

	newChunkedReq := func(target, body string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, target, unknownLenReader{strings.NewReader(body)})
		req.Header.Set("Content-Type", "application/json")
		req.ContentLength = -1
		return req
	}

	recEmptyJSON := httptest.NewRecorder()
	r.ServeHTTP(recEmptyJSON, newChunkedReq("/items", ""))
	if recEmptyJSON.Code != http.StatusBadRequest || !strings.Contains(recEmptyJSON.Body.String(), eowl.ErrEmptyBody.Error()) {
		t.Fatalf("chunked empty JSON: expected 400 containing %q, got %d: %s", eowl.ErrEmptyBody.Error(), recEmptyJSON.Code, recEmptyJSON.Body.String())
	}

	recOptEmpty := httptest.NewRecorder()
	r.ServeHTTP(recOptEmpty, newChunkedReq("/config", ""))
	if recOptEmpty.Code != http.StatusOK {
		t.Fatalf("chunked empty OptionalJSON: expected 200, got %d: %s", recOptEmpty.Code, recOptEmpty.Body.String())
	}
	var cfg testkit.OptConfigJSON
	if err := json.Unmarshal(recOptEmpty.Body.Bytes(), &cfg); err != nil || cfg.Theme != "light" {
		t.Fatalf("chunked empty OptionalJSON: expected theme=light, got %+v err=%v", cfg, err)
	}

	recOptBad := httptest.NewRecorder()
	r.ServeHTTP(recOptBad, newChunkedReq("/config", "{bad"))
	if recOptBad.Code != http.StatusBadRequest {
		t.Fatalf("chunked malformed OptionalJSON: expected 400, got %d: %s", recOptBad.Code, recOptBad.Body.String())
	}
}

func TestGinConcurrentPoolIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	eng := eowl.New(
		eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
			auth := ctx.Header("Authorization")
			if !strings.HasPrefix(auth, "Bearer ") || len(auth) <= len("Bearer ") {
				return nil, eowl.ErrUnauthorized
			}
			tok := strings.TrimPrefix(auth, "Bearer ")
			if tok == "forbidden" {
				return nil, eowl.NewStatusError(http.StatusForbidden, errors.New("forbidden"))
			}
			return testkit.UserClaims{UserID: tok}, nil
		}),
	)

	r := gin.New()
	r.POST("/secure/:id", Wrap5(eng, func(
		c *gin.Context,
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

				req := httptest.NewRequest(http.MethodPost, "/secure/"+wantID+"?page=1", strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Request-Id", wantReqID)
				if authHdr != "" {
					req.Header.Set("Authorization", authHdr)
				}
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)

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
