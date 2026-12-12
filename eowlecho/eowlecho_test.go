package eowlecho

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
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
