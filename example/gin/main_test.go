package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGinExample(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := newRouter()

	t.Run("GET /ping", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("POST /users default and validate", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"name":"bob"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var out UserResp
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.Name != "bob" || out.Role != "member" {
			t.Fatalf("unexpected user resp: %+v", out)
		}

		reqBad := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"name":"bob","role":"root"}`))
		reqBad.Header.Set("Content-Type", "application/json")
		recBad := httptest.NewRecorder()
		r.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid role, got %d: %s", recBad.Code, recBad.Body.String())
		}
	})

	t.Run("GET /users/:id 200 and 404", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/7?verbose=true", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var out UserResp
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.ID != 7 || !out.Verbose {
			t.Fatalf("unexpected resp: %+v", out)
		}

		recNotFound := httptest.NewRecorder()
		r.ServeHTTP(recNotFound, httptest.NewRequest(http.MethodGet, "/users/404", nil))
		if recNotFound.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", recNotFound.Code, recNotFound.Body.String())
		}
	})

	t.Run("GET /me with WithAuthFunc", func(t *testing.T) {
		recUnauth := httptest.NewRecorder()
		r.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, "/me", nil))
		if recUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without token, got %d: %s", recUnauth.Code, recUnauth.Body.String())
		}

		reqAuth := httptest.NewRequest(http.MethodGet, "/me", nil)
		reqAuth.Header.Set("Authorization", "Bearer u-42")
		recAuth := httptest.NewRecorder()
		r.ServeHTTP(recAuth, reqAuth)
		if recAuth.Code != http.StatusOK {
			t.Fatalf("expected 200 with bearer token, got %d: %s", recAuth.Code, recAuth.Body.String())
		}
		var out Claims
		if err := json.Unmarshal(recAuth.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.UserID != "u-42" {
			t.Fatalf("expected user_id=u-42, got %+v", out)
		}
	})
}
