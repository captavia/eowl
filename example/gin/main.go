package main

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/adapter/eowlgin"
)

type Claims struct {
	UserID string `json:"user_id"`
}

type CreateUserReq struct {
	Name string `json:"name" binding:"required"`
	Role string `json:"role"`
}

func (r *CreateUserReq) Default() {
	if r.Role == "" {
		r.Role = "member"
	}
}

func (r *CreateUserReq) Validate() error {
	if r.Role != "member" && r.Role != "admin" {
		return errors.New("role must be member or admin")
	}
	return nil
}

type UserPath struct {
	ID int `uri:"id" binding:"required,gt=0"`
}

type UserQuery struct {
	Verbose bool `form:"verbose"`
}

type UserResp struct {
	ID      int    `json:"id"`
	Name    string `json:"name,omitempty"`
	Role    string `json:"role,omitempty"`
	Verbose bool   `json:"verbose,omitempty"`
}

func newRouter() *gin.Engine {
	r := gin.Default()
	eng := eowl.New(eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
		tok := strings.TrimPrefix(ctx.Header("Authorization"), "Bearer ")
		if tok == "" {
			return nil, eowl.ErrUnauthorized
		}
		return &Claims{UserID: tok}, nil
	}))

	r.GET("/ping", eowlgin.Wrap0(eng, func(c *gin.Context) (map[string]string, error) {
		return map[string]string{"message": "pong"}, nil
	}))

	r.POST("/users", eowlgin.Wrap1(eng, func(c *gin.Context, body *eowl.JSON[CreateUserReq]) (UserResp, error) {
		return UserResp{
			ID:   1,
			Name: body.Data.Name,
			Role: body.Data.Role,
		}, nil
	}))

	r.GET("/users/:id", eowlgin.Wrap2(eng, func(c *gin.Context, p *eowl.Path[UserPath], q *eowl.Query[UserQuery]) (UserResp, error) {
		if p.Data.ID == 404 {
			return UserResp{}, eowl.NewStatusError(http.StatusNotFound, errors.New("user not found"))
		}
		return UserResp{
			ID:      p.Data.ID,
			Name:    "alice",
			Verbose: q.Data.Verbose,
		}, nil
	}))

	r.GET("/me", eowlgin.Wrap1(eng, func(c *gin.Context, auth *eowl.Auth[*Claims]) (*Claims, error) {
		return auth.Data, nil
	}))

	return r
}

func main() {
	r := newRouter()
	if err := r.Run(":8080"); err != nil {
		log.Fatal(err)
	}
}
