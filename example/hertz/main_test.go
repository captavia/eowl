package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/ut"
)

func TestHertzExample(t *testing.T) {
	h := newServer()

	t.Run("GET /ping", func(t *testing.T) {
		rec := ut.PerformRequest(h.Engine, http.MethodGet, "/ping", nil)
		resp := rec.Result()
		if resp.StatusCode() != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode(), resp.Body())
		}
	})

	t.Run("POST /users default and validate", func(t *testing.T) {
		bodyOK := []byte(`{"name":"bob"}`)
		rec := ut.PerformRequest(
			h.Engine,
			http.MethodPost,
			"/users",
			&ut.Body{Body: bytes.NewReader(bodyOK), Len: len(bodyOK)},
			ut.Header{Key: "Content-Type", Value: "application/json"},
		)
		resp := rec.Result()
		if resp.StatusCode() != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode(), resp.Body())
		}
		var out UserResp
		if err := json.Unmarshal(resp.Body(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.Name != "bob" || out.Role != "member" {
			t.Fatalf("unexpected user resp: %+v", out)
		}

		bodyBad := []byte(`{"name":"bob","role":"root"}`)
		recBad := ut.PerformRequest(
			h.Engine,
			http.MethodPost,
			"/users",
			&ut.Body{Body: bytes.NewReader(bodyBad), Len: len(bodyBad)},
			ut.Header{Key: "Content-Type", Value: "application/json"},
		)
		if recBad.Result().StatusCode() != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid role, got %d: %s", recBad.Result().StatusCode(), recBad.Result().Body())
		}
	})

	t.Run("GET /users/:id 200 and 404", func(t *testing.T) {
		rec := ut.PerformRequest(h.Engine, http.MethodGet, "/users/7?verbose=true", nil)
		resp := rec.Result()
		if resp.StatusCode() != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", resp.StatusCode(), resp.Body())
		}
		var out UserResp
		if err := json.Unmarshal(resp.Body(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.ID != 7 || !out.Verbose {
			t.Fatalf("unexpected resp: %+v", out)
		}

		recNotFound := ut.PerformRequest(h.Engine, http.MethodGet, "/users/404", nil)
		if recNotFound.Result().StatusCode() != http.StatusNotFound {
			t.Fatalf("expected 404, got %d: %s", recNotFound.Result().StatusCode(), recNotFound.Result().Body())
		}
	})

	t.Run("GET /me with WithAuthFunc", func(t *testing.T) {
		recUnauth := ut.PerformRequest(h.Engine, http.MethodGet, "/me", nil)
		if recUnauth.Result().StatusCode() != http.StatusUnauthorized {
			t.Fatalf("expected 401 without token, got %d: %s", recUnauth.Result().StatusCode(), recUnauth.Result().Body())
		}

		recAuth := ut.PerformRequest(
			h.Engine,
			http.MethodGet,
			"/me",
			nil,
			ut.Header{Key: "Authorization", Value: "Bearer u-42"},
		)
		resp := recAuth.Result()
		if resp.StatusCode() != http.StatusOK {
			t.Fatalf("expected 200 with bearer token, got %d: %s", resp.StatusCode(), resp.Body())
		}
		var out Claims
		if err := json.Unmarshal(resp.Body(), &out); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if out.UserID != "u-42" {
			t.Fatalf("expected user_id=u-42, got %+v", out)
		}
	})
}
