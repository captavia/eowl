package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSingletonClientExample(t *testing.T) {
	h := newRouter(NewKVStore())

	t.Run("GET /kv/missing returns 404", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/kv/missing", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("PUT /kv/{key} validates blank value and writes singleton store", func(t *testing.T) {
		reqBad := httptest.NewRequest(http.MethodPut, "/kv/greeting", strings.NewReader(`{"value":"   "}`))
		reqBad.Header.Set("Content-Type", "application/json")
		recBad := httptest.NewRecorder()
		h.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for blank value, got %d: %s", recBad.Code, recBad.Body.String())
		}

		reqPut := httptest.NewRequest(http.MethodPut, "/kv/greeting", strings.NewReader(`{"value":"hello"}`))
		reqPut.Header.Set("Content-Type", "application/json")
		recPut := httptest.NewRecorder()
		h.ServeHTTP(recPut, reqPut)
		if recPut.Code != http.StatusOK {
			t.Fatalf("expected 200 on PUT, got %d: %s", recPut.Code, recPut.Body.String())
		}

		recGet := httptest.NewRecorder()
		h.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/kv/greeting", nil))
		if recGet.Code != http.StatusOK {
			t.Fatalf("expected 200 on GET, got %d: %s", recGet.Code, recGet.Body.String())
		}
		var out KVResp
		if err := json.Unmarshal(recGet.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.Key != "greeting" || out.Value != "hello" {
			t.Fatalf("unexpected KV response: %+v", out)
		}
	})
}
