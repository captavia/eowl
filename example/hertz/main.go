package main

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/adapter/eowlhertz"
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

func newServer() *server.Hertz {
	h := server.Default(server.WithHostPorts(":8080"))
	eng := eowl.New(eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
		tok := strings.TrimPrefix(ctx.Header("Authorization"), "Bearer ")
		if tok == "" {
			return nil, eowl.ErrUnauthorized
		}
		return &Claims{UserID: tok}, nil
	}))

	h.GET("/ping", eowlhertz.Wrap0(eng, func(ctx context.Context, c *app.RequestContext) (map[string]string, error) {
		return map[string]string{"message": "pong"}, nil
	}))

	h.POST("/users", eowlhertz.Wrap1(eng, func(ctx context.Context, c *app.RequestContext, body *eowl.JSON[CreateUserReq]) (UserResp, error) {
		return UserResp{
			ID:   1,
			Name: body.Data.Name,
			Role: body.Data.Role,
		}, nil
	}))

	h.GET("/users/:id", eowlhertz.Wrap2(eng, func(ctx context.Context, c *app.RequestContext, p *eowl.Path[UserPath], q *eowl.Query[UserQuery]) (UserResp, error) {
		if p.Data.ID == 404 {
			return UserResp{}, eowl.NewStatusError(http.StatusNotFound, errors.New("user not found"))
		}
		return UserResp{
			ID:      p.Data.ID,
			Name:    "alice",
			Verbose: q.Data.Verbose,
		}, nil
	}))

	h.GET("/me", eowlhertz.Wrap1(eng, func(ctx context.Context, c *app.RequestContext, auth *eowl.Auth[*Claims]) (*Claims, error) {
		return auth.Data, nil
	}))

	return h
}

func main() {
	newServer().Spin()
}
