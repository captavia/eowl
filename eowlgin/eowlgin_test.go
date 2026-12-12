package eowlgin

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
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
