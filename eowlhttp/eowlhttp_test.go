package eowlhttp

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/testkit"
)

type stdDriver struct{}

func (stdDriver) NewRouter(t *testing.T, eng *eowl.Engine, tpl *template.Template) http.Handler {
	mux := http.NewServeMux()
	tplOpt := WithTemplate(tpl)

	mux.HandleFunc("GET /ping", Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (map[string]string, error) {
		return map[string]string{"pong": "ok"}, nil
	}))
	mux.HandleFunc("POST /items", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, j *eowl.JSON[testkit.CreateItemJSON]) (testkit.CreateItemJSON, error) {
		return j.Data, nil
	}))
	mux.HandleFunc("POST /config", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, j *eowl.OptionalJSON[testkit.OptConfigJSON]) (testkit.OptConfigJSON, error) {
		return j.Data, nil
	}))
	mux.HandleFunc("GET /items/{id}", Wrap2(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery]) (map[string]any, error) {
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
	mux.HandleFunc("GET /articles/{slug}", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[testkit.UriPath]) (map[string]string, error) {
		return map[string]string{"slug": p.Data.Slug}, nil
	}))
	mux.HandleFunc("GET /trace/{id}", Wrap3(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "page": q.Data.Page, "req_id": h.Data.RequestID}, nil
	}))
	mux.HandleFunc("PUT /items/{id}", Wrap4(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader], j *eowl.JSON[testkit.CreateItemJSON]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "page": q.Data.Page, "req_id": h.Data.RequestID, "name": j.Data.Name}, nil
	}))
	mux.HandleFunc("POST /secure/{id}", Wrap5(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[testkit.ItemPath], q *eowl.Query[testkit.SearchQuery], h *eowl.Header[testkit.TraceHeader], j *eowl.JSON[testkit.CreateItemJSON], a *eowl.Auth[testkit.UserClaims]) (map[string]any, error) {
		return map[string]any{"id": p.Data.ID, "user_id": a.Data.UserID}, nil
	}))
	mux.HandleFunc("POST /form", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, f *eowl.Form[testkit.FormPayload]) (testkit.FormPayload, error) {
		return f.Data, nil
	}))
	mux.HandleFunc("POST /upload", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, f *eowl.File[testkit.UploadPayload]) (map[string]string, error) {
		name, content, err := testkit.ReadUploadedFile(f.Data.File)
		if err != nil {
			return nil, err
		}
		return map[string]string{"note": f.Data.Note, "filename": name, "content": content}, nil
	}))
	mux.HandleFunc("GET /html", Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (*eowl.HTMLResponse, error) {
		return eowl.HTML("<h1>eowl</h1>"), nil
	}))
	mux.HandleFunc("GET /template", Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (*eowl.HTMLResponse, error) {
		return eowl.HTMLTemplate("greeting.html", map[string]string{"Name": "World"}), nil
	}, tplOpt))
	mux.HandleFunc("GET /redirect", Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (*eowl.RedirectResponse, error) {
		return eowl.Redirect("/target"), nil
	}))
	mux.HandleFunc("GET /redirect-wrapped", Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (string, error) {
		return "", fmt.Errorf("eowl: %w", eowl.RedirectStatus(http.StatusMovedPermanently, "/moved"))
	}))
	mux.HandleFunc("DELETE /nocontent", Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (*eowl.NoContentResponse, error) {
		return eowl.NoContent(), nil
	}))
	mux.HandleFunc("GET /err/conflict", Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (string, error) {
		return "", eowl.NewStatusError(http.StatusConflict, errors.New("conflict"))
	}))
	mux.HandleFunc("GET /err/internal", Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (string, error) {
		return "", errors.New("internal failure")
	}))
	mux.HandleFunc("POST /json-string", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, j *eowl.JSON[string]) (string, error) {
		return j.Data, nil
	}))
	mux.HandleFunc("POST /json-slice", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, j *eowl.JSON[[]int]) ([]int, error) {
		return j.Data, nil
	}))
	mux.HandleFunc("POST /json-map", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, j *eowl.JSON[map[string]any]) (map[string]any, error) {
		return j.Data, nil
	}))
	mux.HandleFunc("GET /state", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, st *eowl.State[*testkit.AppState]) (map[string]string, error) {
		return map[string]string{"app": st.Data.Name}, nil
	}))
	mux.HandleFunc("GET /state-iface", Wrap1(eng, func(w http.ResponseWriter, r *http.Request, st *eowl.State[testkit.AppStateReader]) (map[string]string, error) {
		return map[string]string{"app": st.Data.AppName()}, nil
	}))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if uid := r.Header.Get(testkit.HeaderNativeAuth); uid != "" {
			r = r.WithContext(context.WithValue(r.Context(), eng.AuthKey(), testkit.UserClaims{UserID: uid}))
		} else if uid := r.Header.Get(testkit.HeaderCtxAuth); uid != "" {
			r = r.WithContext(testkit.WithAuthContext(r.Context(), eng.AuthKey(), uid))
		} else if r.Header.Get(testkit.HeaderWrongAuth) != "" {
			r = r.WithContext(context.WithValue(r.Context(), eng.AuthKey(), 12345))
		}
		mux.ServeHTTP(w, r)
	})
}

func TestConformanceStdHTTP(t *testing.T) {
	testkit.RunConformanceSuite(t, stdDriver{})
}

type stdUnwrapResponder struct {
	onOK func(ctx eowl.Context)
}

func (r *stdUnwrapResponder) RespondOK(ctx eowl.Context, data any) error {
	r.onOK(ctx)
	return (&eowl.DefaultResponder{}).RespondOK(ctx, data)
}

func (r *stdUnwrapResponder) RespondError(ctx eowl.Context, err error) error {
	return (&eowl.DefaultResponder{}).RespondError(ctx, err)
}

func TestWithParamFuncAndUnwrap(t *testing.T) {
	type P struct {
		Name string `path:"name"`
	}
	var unwrappedOK bool
	eng := eowl.New(eowl.WithResponder(&stdUnwrapResponder{
		onOK: func(ctx eowl.Context) {
			w, r := Unwrap(ctx)
			unwrappedOK = w != nil && r != nil && r.URL.Path == "/any"
		},
	}))
	h := Wrap1(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[P]) (string, error) {
		if w == nil || r == nil {
			t.Fatal("expected non-nil w and r")
		}
		return p.Data.Name, nil
	}, WithParamFunc(func(r *http.Request, key string) string {
		if key == "name" {
			return "from-custom-router"
		}
		return ""
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/any", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `"from-custom-router"` {
		t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
	}
	if !unwrappedOK {
		t.Fatal("expected eowlhttp.Unwrap to return non-nil ResponseWriter and *http.Request")
	}
}

func TestStdHTTPPrecheckPanic(t *testing.T) {
	type Req struct{ A int }
	t.Run("pointer JSON panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Wrap1 with JSON[*Req] to panic at registration")
			}
		}()
		_ = Wrap1(eowl.New(), func(w http.ResponseWriter, r *http.Request, j *eowl.JSON[*Req]) (int, error) {
			return 0, nil
		})
	})

	t.Run("unconfigured State panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Wrap1 with unconfigured State to panic at registration")
			}
		}()
		_ = Wrap1(eowl.New(), func(w http.ResponseWriter, r *http.Request, st *eowl.State[*testkit.AppState]) (int, error) {
			return 0, nil
		})
	})
}
