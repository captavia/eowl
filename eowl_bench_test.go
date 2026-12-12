package eowl

import (
	"encoding/json"
	"testing"
)

type benchJSONReq struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Age     int    `json:"age"`
	Address string `json:"address"`
}

func BenchmarkRun0(b *testing.B) {
	eng := New()
	ctx := newMockCtx()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Run0(eng, ctx, ctx, func(_ *mockCtx) (string, error) {
			return "ok", nil
		})
	}
}

func BenchmarkRun1_JSON(b *testing.B) {
	eng := New()
	payload := []byte(`{"name":"alice","email":"alice@example.com","age":28,"address":"123 Main St"}`)
	ctx := newMockCtx()
	ctx.bindJSONFn = func(dst any) error {
		return json.Unmarshal(payload, dst)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Run1(eng, ctx, ctx, func(_ *mockCtx, req *JSON[benchJSONReq]) (string, error) {
			return req.Data.Name, nil
		})
	}
}
