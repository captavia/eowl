package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestMetaExample(t *testing.T) {
	h := newRouter()

	t.Run("GET /whoami reads X-Forwarded-For and User-Agent", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")
		req.Header.Set("User-Agent", "eowl-test/1.0")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var out RequestMeta
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.Method != http.MethodGet || out.Path != "/whoami" || out.UserAgent != "eowl-test/1.0" || out.ClientIP != "203.0.113.10" {
			t.Fatalf("unexpected request meta: %+v", out)
		}
	})

	t.Run("GET /items/{id} combines Path and RequestMeta RemoteAddr", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/items/42", nil)
		req.RemoteAddr = "192.0.2.55:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var out ItemResp
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.ID != "42" || out.ClientIP != "192.0.2.55" {
			t.Fatalf("unexpected item response: %+v", out)
		}
	})
}
