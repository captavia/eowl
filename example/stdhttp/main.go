package main

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/adapter/eowlhttp"
)

type Claims struct {
	UserID string `json:"user_id"`
}

type CreateUserReq struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

func (r *CreateUserReq) Default() {
	if r.Role == "" {
		r.Role = "member"
	}
}

func (r *CreateUserReq) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("name is required")
	}
	if r.Role != "member" && r.Role != "admin" {
		return errors.New("role must be member or admin")
	}
	return nil
}

type UserPath struct {
	ID int `path:"id"`
}

func (p *UserPath) Validate() error {
	if p.ID <= 0 {
		return errors.New("id must be positive")
	}
	return nil
}

type UserQuery struct {
	Verbose bool `query:"verbose"`
}

type UserResp struct {
	ID      int    `json:"id"`
	Name    string `json:"name,omitempty"`
	Role    string `json:"role,omitempty"`
	Verbose bool   `json:"verbose,omitempty"`
}

func newRouter() http.Handler {
	mux := http.NewServeMux()
	eng := eowl.New(eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
		tok := strings.TrimPrefix(ctx.Header("Authorization"), "Bearer ")
		if tok == "" {
			return nil, eowl.ErrUnauthorized
		}
		return &Claims{UserID: tok}, nil
	}))

	mux.HandleFunc("GET /ping", eowlhttp.Wrap0(eng, func(w http.ResponseWriter, r *http.Request) (map[string]string, error) {
		return map[string]string{"message": "pong"}, nil
	}))

	mux.HandleFunc("POST /users", eowlhttp.Wrap1(eng, func(w http.ResponseWriter, r *http.Request, body *eowl.JSON[CreateUserReq]) (UserResp, error) {
		return UserResp{
			ID:   1,
			Name: body.Data.Name,
			Role: body.Data.Role,
		}, nil
	}))

	mux.HandleFunc("GET /users/{id}", eowlhttp.Wrap2(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[UserPath], q *eowl.Query[UserQuery]) (UserResp, error) {
		if p.Data.ID == 404 {
			return UserResp{}, eowl.NewStatusError(http.StatusNotFound, errors.New("user not found"))
		}
		return UserResp{
			ID:      p.Data.ID,
			Name:    "alice",
			Verbose: q.Data.Verbose,
		}, nil
	}))

	mux.HandleFunc("GET /me", eowlhttp.Wrap1(eng, func(w http.ResponseWriter, r *http.Request, auth *eowl.Auth[*Claims]) (*Claims, error) {
		return auth.Data, nil
	}))

	return mux
}

func main() {
	if err := http.ListenAndServe(":8080", newRouter()); err != nil {
		log.Fatal(err)
	}
}
