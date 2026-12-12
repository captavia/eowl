package eowlhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/captavia/eowl"
)

type stdBenchJSON struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Age     int    `json:"age"`
	Address string `json:"address"`
}

type stdBenchQuery struct {
	Page     int      `query:"page"`
	PageSize int      `query:"page_size"`
	Keyword  string   `query:"keyword"`
	Tags     []string `query:"tag"`
}

type stdBenchHeader struct {
	RequestID string `header:"X-Request-Id"`
	Auth      string `header:"Authorization"`
}

func BenchmarkStdHTTPWrap1_JSON(b *testing.B) {
	eng := eowl.New()
	h := Wrap1(eng, func(_ http.ResponseWriter, _ *http.Request, req *eowl.JSON[stdBenchJSON]) (string, error) {
		return req.Data.Name, nil
	})
	body := `{"name":"alice","email":"alice@example.com","age":28,"address":"123 Main St"}`

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		h(rec, req)
	}
}

func BenchmarkStdHTTPWrap1_Query(b *testing.B) {
	eng := eowl.New()
	h := Wrap1(eng, func(_ http.ResponseWriter, _ *http.Request, q *eowl.Query[stdBenchQuery]) (int, error) {
		return q.Data.Page, nil
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test?page=1&page_size=20&keyword=go&tag=a&tag=b", nil)
		h(rec, req)
	}
}

func BenchmarkStdHTTPWrap1_Header(b *testing.B) {
	eng := eowl.New()
	h := Wrap1(eng, func(_ http.ResponseWriter, _ *http.Request, h *eowl.Header[stdBenchHeader]) (string, error) {
		return h.Data.RequestID, nil
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("X-Request-Id", "rid-1")
		req.Header.Set("Authorization", "Bearer tok")
		h(rec, req)
	}
}
