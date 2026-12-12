package testkit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/captavia/eowl"
)

// ConformanceDriver adapts a concrete HTTP framework adapter to the shared conformance suite.
// Each adapter registers the canonical routes using its own native handler signatures and Wrap0..Wrap5.
type ConformanceDriver interface {
	NewRouter(t *testing.T, eng *eowl.Engine, tpl *template.Template) http.Handler
}

// Shared DTOs used across all framework adapters.

type ItemPath struct {
	ID string `path:"id" uri:"id" param:"id"`
}

type UriPath struct {
	Slug string `path:"slug" uri:"slug" param:"slug"`
}

type SearchQuery struct {
	Page  int       `query:"page" form:"page"`
	Limit *int      `query:"limit" form:"limit"`
	Tags  []string  `query:"tag" form:"tag"`
	Since time.Time `query:"since" form:"since" time_format:"2006-01-02T15:04:05Z07:00"`
}

func (q *SearchQuery) Default() {
	if q.Page == 0 {
		q.Page = 1
	}
}

type TraceHeader struct {
	RequestID string `header:"X-Request-ID"`
}

type CreateItemJSON struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func (j *CreateItemJSON) Default() {
	if j.Count == 0 {
		j.Count = 5
	}
}

func (j *CreateItemJSON) Validate() error {
	if j.Name == "" {
		return errors.New("name is required")
	}
	if j.Count < 0 {
		return errors.New("count must be non-negative")
	}
	return nil
}

type OptConfigJSON struct {
	Theme string `json:"theme"`
}

func (o *OptConfigJSON) Default() {
	o.Theme = "light"
}

type FormPayload struct {
	Title string `form:"title"`
	Qty   int    `form:"qty"`
}

type UploadPayload struct {
	Note string                `form:"note"`
	File *multipart.FileHeader `form:"file"`
}

type UserClaims struct {
	UserID string `json:"user_id"`
}

type AppStateReader interface {
	AppName() string
}

type AppState struct {
	Name string
}

func (s *AppState) AppName() string { return s.Name }

// ContextKey is a non-string key used to verify StdContext().Value fallback.
type ContextKey struct{}

// HeaderAuthMiddlewareKey is the test header used by adapter test routers to populate auth claims.
const HeaderNativeAuth = "X-Test-Auth"
const HeaderCtxAuth = "X-Test-Ctx-Auth"
const HeaderWrongAuth = "X-Test-Wrong-Auth"

// ReadUploadedFile reads filename and body content from a multipart FileHeader.
func ReadUploadedFile(fh *multipart.FileHeader) (string, string, error) {
	if fh == nil {
		return "", "", errors.New("missing file")
	}
	f, err := fh.Open()
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return "", "", err
	}
	return fh.Filename, string(b), nil
}

// NewTestTemplate builds the shared HTML template used for RenderHTML conformance checks.
func NewTestTemplate() *template.Template {
	return template.Must(template.New("greeting.html").Parse(`<html><body>Hello, {{.Name}}!</body></html>`))
}

// RunConformanceSuite executes all behavioral assertions against a framework adapter.
func RunConformanceSuite(t *testing.T, driver ConformanceDriver) {
	t.Helper()

	eng := eowl.New(
		eowl.WithState(&AppState{Name: "eowl-conformance"}),
		eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
			if authz := ctx.Header("Authorization"); strings.HasPrefix(authz, "Bearer ") {
				tok := strings.TrimPrefix(authz, "Bearer ")
				if tok == "forbidden" {
					return nil, eowl.NewStatusError(http.StatusForbidden, errors.New("forbidden"))
				}
				if tok != "" {
					return UserClaims{UserID: tok}, nil
				}
			}
			if sid, err := ctx.Cookie("session"); err == nil && sid != "" {
				return UserClaims{UserID: sid}, nil
			}
			return nil, eowl.ErrUnauthorized
		}),
	)

	h := driver.NewRouter(t, eng, NewTestTemplate())

	t.Run("Wrap0_JSON_OK", func(t *testing.T) {
		rec := doReq(h, http.MethodGet, "/ping", nil, nil)
		assertStatus(t, rec, http.StatusOK)
		var out map[string]string
		decodeJSON(t, rec, &out)
		if out["pong"] != "ok" {
			t.Fatalf("unexpected body: %v", out)
		}
	})

	t.Run("Wrap1_JSON_Default_And_Validate", func(t *testing.T) {
		rec := doJSON(h, http.MethodPost, "/items", `{"name":"widget"}`, nil)
		assertStatus(t, rec, http.StatusOK)
		var out CreateItemJSON
		decodeJSON(t, rec, &out)
		if out.Name != "widget" || out.Count != 5 {
			t.Fatalf("expected name=widget count=5, got %+v", out)
		}
	})

	t.Run("Wrap1_JSON_Validation_And_EmptyBody_Errors", func(t *testing.T) {
		rec := doJSON(h, http.MethodPost, "/items", `{"count":1}`, nil)
		assertStatus(t, rec, http.StatusBadRequest)

		recEmpty := doJSON(h, http.MethodPost, "/items", ``, nil)
		assertStatus(t, recEmpty, http.StatusBadRequest)
	})

	t.Run("Wrap1_OptionalJSON_EmptyBody_Preserves_Defaults", func(t *testing.T) {
		rec := doJSON(h, http.MethodPost, "/config", ``, nil)
		assertStatus(t, rec, http.StatusOK)
		var out OptConfigJSON
		decodeJSON(t, rec, &out)
		if out.Theme != "light" {
			t.Fatalf("expected theme=light, got %+v", out)
		}
	})

	t.Run("Wrap2_Path_And_Query", func(t *testing.T) {
		rec := doReq(h, http.MethodGet, "/items/42?limit=25&tag=a&tag=b&since=2026-05-01T00:00:00Z", nil, nil)
		assertStatus(t, rec, http.StatusOK)
		var out struct {
			ID    string   `json:"id"`
			Page  int      `json:"page"`
			Limit int      `json:"limit"`
			Tags  []string `json:"tags"`
			Year  int      `json:"year"`
		}
		decodeJSON(t, rec, &out)
		if out.ID != "42" || out.Page != 1 || out.Limit != 25 || len(out.Tags) != 2 || out.Year != 2026 {
			t.Fatalf("unexpected Wrap2 response: %+v", out)
		}
	})

	t.Run("Wrap2_UriTag_Compat", func(t *testing.T) {
		rec := doReq(h, http.MethodGet, "/articles/hello-go", nil, nil)
		assertStatus(t, rec, http.StatusOK)
		var out map[string]string
		decodeJSON(t, rec, &out)
		if out["slug"] != "hello-go" {
			t.Fatalf("expected slug=hello-go, got %v", out)
		}
	})

	t.Run("Wrap3_Path_Query_Header", func(t *testing.T) {
		rec := doReq(h, http.MethodGet, "/trace/item-9?page=3", nil, map[string]string{
			"x-request-id": "rid-777",
		})
		assertStatus(t, rec, http.StatusOK)
		var out map[string]any
		decodeJSON(t, rec, &out)
		if out["id"] != "item-9" || out["req_id"] != "rid-777" || int(out["page"].(float64)) != 3 {
			t.Fatalf("unexpected Wrap3 response: %v", out)
		}
	})

	t.Run("Wrap4_Path_Query_Header_JSON", func(t *testing.T) {
		rec := doJSON(h, http.MethodPut, "/items/99?page=2", `{"name":"updated","count":8}`, map[string]string{
			"X-Request-Id": "rid-99",
		})
		assertStatus(t, rec, http.StatusOK)
		var out map[string]any
		decodeJSON(t, rec, &out)
		if out["id"] != "99" || out["req_id"] != "rid-99" || out["name"] != "updated" {
			t.Fatalf("unexpected Wrap4 response: %v", out)
		}
	})

	t.Run("Wrap5_With_NativeKV_Auth_And_ContextFallback", func(t *testing.T) {
		// 1) Missing auth -> 401
		recUnauth := doJSON(h, http.MethodPost, "/secure/5?page=1", `{"name":"sec","count":1}`, map[string]string{
			"X-Request-Id": "rid-1",
		})
		assertStatus(t, recUnauth, http.StatusUnauthorized)

		// 2) Wrong claims type -> 500
		recWrong := doJSON(h, http.MethodPost, "/secure/5?page=1", `{"name":"sec","count":1}`, map[string]string{
			"X-Request-Id":  "rid-1",
			HeaderWrongAuth: "1",
		})
		assertStatus(t, recWrong, http.StatusInternalServerError)

		// 3) Native KV auth -> 200
		recNative := doJSON(h, http.MethodPost, "/secure/5?page=1", `{"name":"sec","count":1}`, map[string]string{
			"X-Request-Id":   "rid-2",
			HeaderNativeAuth: "u-100",
		})
		assertStatus(t, recNative, http.StatusOK)
		var out map[string]any
		decodeJSON(t, recNative, &out)
		if out["user_id"] != "u-100" {
			t.Fatalf("expected user_id=u-100, got %v", out)
		}

		// 4) StdContext fallback auth -> 200
		recCtx := doJSON(h, http.MethodPost, "/secure/5?page=1", `{"name":"sec","count":1}`, map[string]string{
			"X-Request-Id": "rid-3",
			HeaderCtxAuth:  "u-200",
		})
		assertStatus(t, recCtx, http.StatusOK)
		decodeJSON(t, recCtx, &out)
		if out["user_id"] != "u-200" {
			t.Fatalf("expected user_id=u-200 from context fallback, got %v", out)
		}

		// 5) WithAuthFunc via Authorization header -> 200, forbidden -> 403
		recBearer := doJSON(h, http.MethodPost, "/secure/5?page=1", `{"name":"sec","count":1}`, map[string]string{
			"X-Request-Id":  "rid-4",
			"Authorization": "Bearer u-300",
		})
		assertStatus(t, recBearer, http.StatusOK)
		decodeJSON(t, recBearer, &out)
		if out["user_id"] != "u-300" {
			t.Fatalf("expected user_id=u-300 from AuthFunc header, got %v", out)
		}

		recForbidden := doJSON(h, http.MethodPost, "/secure/5?page=1", `{"name":"sec","count":1}`, map[string]string{
			"X-Request-Id":  "rid-5",
			"Authorization": "Bearer forbidden",
		})
		assertStatus(t, recForbidden, http.StatusForbidden)

		// 6) WithAuthFunc via Cookie -> 200
		reqCookie := httptest.NewRequest(http.MethodPost, "/secure/5?page=1", strings.NewReader(`{"name":"sec","count":1}`))
		reqCookie.Header.Set("Content-Type", "application/json")
		reqCookie.Header.Set("X-Request-Id", "rid-6")
		reqCookie.AddCookie(&http.Cookie{Name: "session", Value: "u-cookie"})
		recCookie := httptest.NewRecorder()
		h.ServeHTTP(recCookie, reqCookie)
		assertStatus(t, recCookie, http.StatusOK)
		decodeJSON(t, recCookie, &out)
		if out["user_id"] != "u-cookie" {
			t.Fatalf("expected user_id=u-cookie from AuthFunc cookie, got %v", out)
		}
	})

	t.Run("Form_URLEncoded", func(t *testing.T) {
		rec := doReq(h, http.MethodPost, "/form", strings.NewReader("title=hello&qty=7"), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
		})
		assertStatus(t, rec, http.StatusOK)
		var out FormPayload
		decodeJSON(t, rec, &out)
		if out.Title != "hello" || out.Qty != 7 {
			t.Fatalf("unexpected form out: %+v", out)
		}
	})

	t.Run("File_Multipart_Upload", func(t *testing.T) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("note", "my-note")
		fw, _ := mw.CreateFormFile("file", "sample.txt")
		_, _ = fw.Write([]byte("hello-multipart"))
		_ = mw.Close()

		rec := doReq(h, http.MethodPost, "/upload", &buf, map[string]string{
			"Content-Type": mw.FormDataContentType(),
		})
		assertStatus(t, rec, http.StatusOK)
		var out map[string]string
		decodeJSON(t, rec, &out)
		if out["note"] != "my-note" || out["filename"] != "sample.txt" || out["content"] != "hello-multipart" {
			t.Fatalf("unexpected upload out: %v", out)
		}
	})

	t.Run("MultiResponses_HTML_Template_Redirect_NoContent_Wrapped", func(t *testing.T) {
		recHTML := doReq(h, http.MethodGet, "/html", nil, nil)
		assertStatus(t, recHTML, http.StatusOK)
		if !strings.Contains(recHTML.Header().Get("Content-Type"), "text/html") || recHTML.Body.String() != "<h1>eowl</h1>" {
			t.Fatalf("unexpected html response: %d %q %q", recHTML.Code, recHTML.Header().Get("Content-Type"), recHTML.Body.String())
		}

		recTpl := doReq(h, http.MethodGet, "/template", nil, nil)
		assertStatus(t, recTpl, http.StatusOK)
		if !strings.Contains(recTpl.Body.String(), "Hello, World!") {
			t.Fatalf("unexpected template body: %q", recTpl.Body.String())
		}

		recRedir := doReq(h, http.MethodGet, "/redirect", nil, nil)
		assertStatus(t, recRedir, http.StatusFound)
		if recRedir.Header().Get("Location") != "/target" {
			t.Fatalf("expected Location=/target, got %q", recRedir.Header().Get("Location"))
		}

		recWrapped := doReq(h, http.MethodGet, "/redirect-wrapped", nil, nil)
		assertStatus(t, recWrapped, http.StatusMovedPermanently)
		if recWrapped.Header().Get("Location") != "/moved" {
			t.Fatalf("expected Location=/moved, got %q", recWrapped.Header().Get("Location"))
		}

		recNC := doReq(h, http.MethodDelete, "/nocontent", nil, nil)
		assertStatus(t, recNC, http.StatusNoContent)
	})

	t.Run("Business_Errors_StatusCoder_And_Generic", func(t *testing.T) {
		recConflict := doReq(h, http.MethodGet, "/err/conflict", nil, nil)
		assertStatus(t, recConflict, http.StatusConflict)

		recInternal := doReq(h, http.MethodGet, "/err/internal", nil, nil)
		assertStatus(t, recInternal, http.StatusInternalServerError)
	})

	t.Run("NonStruct_JSON_String_Slice_Map", func(t *testing.T) {
		recStr := doJSON(h, http.MethodPost, "/json-string", `"hello-eowl"`, nil)
		assertStatus(t, recStr, http.StatusOK)
		var s string
		decodeJSON(t, recStr, &s)
		if s != "hello-eowl" {
			t.Fatalf("expected hello-eowl, got %q", s)
		}

		recSlice := doJSON(h, http.MethodPost, "/json-slice", `[10,20,30]`, nil)
		assertStatus(t, recSlice, http.StatusOK)
		var nums []int
		decodeJSON(t, recSlice, &nums)
		if len(nums) != 3 || nums[0] != 10 || nums[2] != 30 {
			t.Fatalf("expected [10 20 30], got %v", nums)
		}

		recMap := doJSON(h, http.MethodPost, "/json-map", `{"role":"admin"}`, nil)
		assertStatus(t, recMap, http.StatusOK)
		var m map[string]any
		decodeJSON(t, recMap, &m)
		if m["role"] != "admin" {
			t.Fatalf("expected role=admin, got %v", m)
		}
	})

	t.Run("State_Concrete_And_Interface", func(t *testing.T) {
		recConcrete := doReq(h, http.MethodGet, "/state", nil, nil)
		assertStatus(t, recConcrete, http.StatusOK)
		var out map[string]string
		decodeJSON(t, recConcrete, &out)
		if out["app"] != "eowl-conformance" {
			t.Fatalf("expected app=eowl-conformance from /state, got %v", out)
		}

		recIface := doReq(h, http.MethodGet, "/state-iface", nil, nil)
		assertStatus(t, recIface, http.StatusOK)
		out = nil
		decodeJSON(t, recIface, &out)
		if out["app"] != "eowl-conformance" {
			t.Fatalf("expected app=eowl-conformance from /state-iface, got %v", out)
		}
	})
}

// WithAuthContext injects UserClaims into ctx under eowl.Default().AuthKey() (used by adapters to test StdContext fallback).
func WithAuthContext(ctx context.Context, key any, userID string) context.Context {
	return context.WithValue(ctx, key, UserClaims{UserID: userID})
}

func doJSON(h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	if headers == nil {
		headers = map[string]string{}
	}
	headers["Content-Type"] = "application/json"
	return doReq(h, method, target, strings.NewReader(body), headers)
}

func doReq(h http.Handler, method, target string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, body)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("expected status %d, got %d; body=%s", want, rec.Code, rec.Body.String())
	}
}

func decodeJSON(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("failed to decode JSON %q: %v", rec.Body.String(), err)
	}
}
