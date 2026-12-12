package eowlhttp

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/captavia/eowl"
)

func TestFastBinderPathTagPriorityAndTypes(t *testing.T) {
	type Embedded struct {
		Tenant string `param:"tenant"`
	}
	type Req struct {
		Embedded
		ID     uint64 `path:"id"`
		Slug   string `uri:"slug"`
		Hidden string `path:"-"`
		unexp  string `path:"unexp"`
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.SetPathValue("tenant", "acme")
	req.SetPathValue("id", "42")
	req.SetPathValue("slug", "hello-world")
	req.SetPathValue("Hidden", "nope")
	req.SetPathValue("unexp", "nope")

	var out Req
	if err := defaultFastBinder.BindPath(req, nil, &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Tenant != "acme" || out.ID != 42 || out.Slug != "hello-world" {
		t.Fatalf("unexpected bound path data: %+v", out)
	}
	if out.Hidden != "" || out.unexp != "" {
		t.Fatalf("expected skipped/unexported fields empty: %+v", out)
	}
}

func TestFastBinderQueryScalarsPointersSlicesAndTextUnmarshaler(t *testing.T) {
	type EmbeddedPtr struct {
		Page int `query:"page"`
	}
	type Req struct {
		*EmbeddedPtr
		Name    string    `query:"name"`
		Active  bool      `form:"active"`
		Score   float64   `query:"score"`
		Tags    []string  `query:"tag"`
		IDs     []int     `query:"id"`
		OptInt  *int      `query:"opt"`
		Unset   *int      `query:"unset"`
		Since   time.Time `query:"since"`
		RawNote []byte    `query:"note"`
	}

	req := httptest.NewRequest(http.MethodGet,
		"/q?page=3&name=alice&active=true&score=9.5&tag=go&tag=rust&id=10&id=20&opt=7&since=2026-01-02T03:04:05Z&note=abc",
		nil)

	var out Req
	if err := defaultFastBinder.BindQuery(req, req.URL.Query(), &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.EmbeddedPtr == nil || out.Page != 3 {
		t.Fatalf("expected embedded pointer initialized with page=3, got %+v", out.EmbeddedPtr)
	}
	if out.Name != "alice" || !out.Active || out.Score != 9.5 {
		t.Fatalf("unexpected scalar fields: %+v", out)
	}
	if len(out.Tags) != 2 || out.Tags[0] != "go" || out.Tags[1] != "rust" {
		t.Fatalf("unexpected string slice: %v", out.Tags)
	}
	if len(out.IDs) != 2 || out.IDs[0] != 10 || out.IDs[1] != 20 {
		t.Fatalf("unexpected int slice: %v", out.IDs)
	}
	if out.OptInt == nil || *out.OptInt != 7 || out.Unset != nil {
		t.Fatalf("unexpected pointer binding: opt=%v unset=%v", out.OptInt, out.Unset)
	}
	if out.Since.Year() != 2026 || out.Since.Month() != 1 || out.Since.Day() != 2 {
		t.Fatalf("unexpected time.Time: %v", out.Since)
	}
	if string(out.RawNote) != "abc" {
		t.Fatalf("unexpected []byte: %q", out.RawNote)
	}
}

func TestFastBinderHeaderAndInvalidNumber(t *testing.T) {
	type HReq struct {
		RequestID string   `header:"x-request-id"`
		Scopes    []string `header:"X-Scope"`
	}
	req := httptest.NewRequest(http.MethodGet, "/h", nil)
	req.Header.Add("X-Request-Id", "req-123")
	req.Header.Add("x-scope", "read")
	req.Header.Add("X-SCOPE", "write")

	var out HReq
	if err := defaultFastBinder.BindHeader(req, &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.RequestID != "req-123" || len(out.Scopes) != 2 {
		t.Fatalf("unexpected headers: %+v", out)
	}

	type NumReq struct {
		Count int `query:"count"`
	}
	reqBad := httptest.NewRequest(http.MethodGet, "/q?count=bad", nil)
	var num NumReq
	err := defaultFastBinder.BindQuery(reqBad, reqBad.URL.Query(), &num)
	if err == nil {
		t.Fatal("expected error for invalid int")
	}
	if sc, ok := err.(eowl.StatusCoder); !ok || sc.HTTPStatus() != http.StatusBadRequest {
		t.Fatalf("expected 400 status, got %v", err)
	}
}

func TestFastBinderMultipartSliceFiles(t *testing.T) {
	type Req struct {
		Title  string                  `form:"title"`
		Avatar *multipart.FileHeader   `form:"avatar"`
		Docs   []*multipart.FileHeader `form:"docs"`
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("title", "upload-test")
	fw1, _ := w.CreateFormFile("avatar", "a.txt")
	_, _ = fw1.Write([]byte("avatar-bytes"))
	fw2, _ := w.CreateFormFile("docs", "d1.txt")
	_, _ = fw2.Write([]byte("doc1"))
	fw3, _ := w.CreateFormFile("docs", "d2.txt")
	_, _ = fw3.Write([]byte("doc2"))
	_ = w.Close()

	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())

	var out Req
	if err := defaultFastBinder.BindFile(req, 1<<20, &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Title != "upload-test" || out.Avatar == nil || out.Avatar.Filename != "a.txt" || len(out.Docs) != 2 {
		t.Fatalf("unexpected multipart output: %+v", out)
	}
}

func TestFastBinderNonStructError(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.SetPathValue("x", "1")
	var s string
	if err := defaultFastBinder.BindPath(req, nil, &s); err == nil || !strings.Contains(err.Error(), "struct") {
		t.Fatalf("expected struct error, got %v", err)
	}
}
