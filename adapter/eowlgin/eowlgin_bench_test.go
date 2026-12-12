package eowlgin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"github.com/captavia/eowl"
)

type benchRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Age     int    `json:"age"`
	Address string `json:"address"`
}

type benchResponse struct {
	Status string `json:"status"`
}

type benchQuery struct {
	Page     int      `form:"page"`
	PageSize int      `form:"page_size"`
	Keyword  string   `form:"keyword"`
	Tags     []string `form:"tag"`
}

type benchPath struct {
	ID string `uri:"id"`
}

type benchHeader struct {
	RequestID string `header:"X-Request-Id"`
	Auth      string `header:"Authorization"`
}

func BenchmarkGinWrap0(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	eng := eowl.New()
	h := Wrap0(eng, func(c *gin.Context) (benchResponse, error) {
		return benchResponse{Status: "ok"}, nil
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		h(c)
	}
}

func BenchmarkGinDirect0(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	h := func(c *gin.Context) {
		c.JSON(http.StatusOK, benchResponse{Status: "ok"})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		h(c)
	}
}

func BenchmarkGinWrap1_JSON(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	eng := eowl.New()
	h := Wrap1(eng, func(c *gin.Context, req *eowl.JSON[benchRequest]) (benchResponse, error) {
		return benchResponse{Status: req.Data.Name}, nil
	})
	jsonBody := `{"name":"test","email":"test@example.com","age":25,"address":"123 Main St"}`

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(jsonBody))
		req.Header.Set("Content-Type", "application/json")
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		h(c)
	}
}

func BenchmarkGinDirectBind_JSON(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	h := func(c *gin.Context) {
		var req benchRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, benchResponse{Status: req.Name})
	}
	jsonBody := `{"name":"test","email":"test@example.com","age":25,"address":"123 Main St"}`

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(jsonBody))
		req.Header.Set("Content-Type", "application/json")
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		h(c)
	}
}

func BenchmarkGinWrap1_Query(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	eng := eowl.New()
	h := Wrap1(eng, func(c *gin.Context, q *eowl.Query[benchQuery]) (benchResponse, error) {
		return benchResponse{Status: q.Data.Keyword}, nil
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test?page=1&page_size=20&keyword=go&tag=a&tag=b", nil)
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		h(c)
	}
}

func BenchmarkGinDirectBind_Query(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	h := func(c *gin.Context) {
		var q benchQuery
		if err := c.ShouldBindWith(&q, binding.Query); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, benchResponse{Status: q.Keyword})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test?page=1&page_size=20&keyword=go&tag=a&tag=b", nil)
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		h(c)
	}
}

func BenchmarkGinWrap1_Path(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	eng := eowl.New()
	h := Wrap1(eng, func(c *gin.Context, p *eowl.Path[benchPath]) (benchResponse, error) {
		return benchResponse{Status: p.Data.ID}, nil
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/items/42", nil)
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{{Key: "id", Value: "42"}}
		h(c)
	}
}

func BenchmarkGinDirectBind_Path(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	h := func(c *gin.Context) {
		var p benchPath
		if err := c.ShouldBindUri(&p); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, benchResponse{Status: p.ID})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/items/42", nil)
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{{Key: "id", Value: "42"}}
		h(c)
	}
}

func BenchmarkGinWrap1_Header(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	eng := eowl.New()
	h := Wrap1(eng, func(c *gin.Context, hdr *eowl.Header[benchHeader]) (benchResponse, error) {
		return benchResponse{Status: hdr.Data.RequestID}, nil
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("X-Request-Id", "rid-1")
		req.Header.Set("Authorization", "Bearer tok")
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		h(c)
	}
}

func BenchmarkGinDirectBind_Header(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	h := func(c *gin.Context) {
		var hdr benchHeader
		if err := c.ShouldBindHeader(&hdr); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, benchResponse{Status: hdr.RequestID})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("X-Request-Id", "rid-1")
		req.Header.Set("Authorization", "Bearer tok")
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		h(c)
	}
}
