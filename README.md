# eowl

`eowl` is a zero-dependency, Axum-inspired declarative HTTP handler extractor and responder library for Go. It keeps your existing router, middleware ecosystem, and native handler context (`net/http`, Gin, Echo, Hertz), while eliminating repetitive `ShouldBind*` / `Validate` / JSON response boilerplate using typed `(Res, error)` handlers.

## Features

- **Zero-dependency core (`github.com/captavia/eowl`)**: Standard library only; delegates binding and JSON serialization directly to each framework's native implementation, preserving native struct tags (`uri`/`form`/`binding` in Gin, `param`/`query` in Echo, `path`/`query` in Hertz).
- **Fail-fast startup checks**: Route registration (`Wrap1`–`Wrap5`) validates extractor misuse (e.g. pointer `JSON[*Req]`, unconfigured/mismatched `State[T]`) at startup with zero per-request reflection overhead.
- **Extensible**: Plug in custom request extractors (`eowl.Extractor`), declarative auth (`WithAuthFunc`), shared state (`WithState`), or unified `{code, msg, data}` response envelopes (`WithResponder`).

## Install

```bash
# Core + standard library net/http adapter (Go 1.22+)
go get github.com/captavia/eowl

# Framework adapters (isolated modules, pick what you use)
go get github.com/captavia/eowl/adapter/eowlgin
go get github.com/captavia/eowl/adapter/eowlecho
go get github.com/captavia/eowl/adapter/eowlhertz
```

## Quick Start (Gin)

```go
package main

import (
	"errors"
	"net/http"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/adapter/eowlgin"
	"github.com/gin-gonic/gin"
)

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
	Name    string `json:"name"`
	Role    string `json:"role,omitempty"`
	Verbose bool   `json:"verbose,omitempty"`
}

func main() {
	r := gin.Default()
	eng := eowl.New()

	r.POST("/users", eowlgin.Wrap1(eng, func(c *gin.Context, body *eowl.JSON[CreateUserReq]) (UserResp, error) {
		return UserResp{ID: 1, Name: body.Data.Name, Role: body.Data.Role}, nil
	}))

	r.GET("/users/:id", eowlgin.Wrap2(eng, func(c *gin.Context, p *eowl.Path[UserPath], q *eowl.Query[UserQuery]) (UserResp, error) {
		if p.Data.ID == 404 {
			return UserResp{}, eowl.NewStatusError(http.StatusNotFound, errors.New("user not found"))
		}
		return UserResp{ID: p.Data.ID, Name: "alice", Verbose: q.Data.Verbose}, nil
	}))

	_ = r.Run(":8080")
}
```

## Other Frameworks

All adapters preserve the underlying framework's native context as the first handler argument:

```go
// net/http (Go 1.22+)
mux.HandleFunc("GET /users/{id}", eowlhttp.Wrap2(eng, func(
	w http.ResponseWriter, r *http.Request, p *eowl.Path[UserPath], q *eowl.Query[UserQuery],
) (UserResp, error) {
	return UserResp{ID: p.Data.ID, Verbose: q.Data.Verbose}, nil
}))

// Echo
e.GET("/users/:id", eowlecho.Wrap2(eng, func(
	c echo.Context, p *eowl.Path[UserPath], q *eowl.Query[UserQuery],
) (UserResp, error) {
	return UserResp{ID: p.Data.ID, Verbose: q.Data.Verbose}, nil
}))

// Hertz
h.GET("/users/:id", eowlhertz.Wrap2(eng, func(
	ctx context.Context, c *app.RequestContext, p *eowl.Path[UserPath], q *eowl.Query[UserQuery],
) (UserResp, error) {
	return UserResp{ID: p.Data.ID, Verbose: q.Data.Verbose}, nil
}))
```

## Declarative Auth & Shared State

Configure `WithAuthFunc` (no separate auth middleware needed) and `WithState` (zero-reflection assertion, checked at route registration) on `eowl.Engine`:

```go
eng := eowl.New(
	eowl.WithState(appState),
	eowl.WithAuthFunc(func(ctx eowl.Context) (any, error) {
		tok := strings.TrimPrefix(ctx.Header("Authorization"), "Bearer ")
		if tok == "" {
			return nil, eowl.ErrUnauthorized
		}
		return &Claims{UserID: tok}, nil
	}),
)

r.GET("/me", eowlgin.Wrap2(eng, func(
	c *gin.Context,
	st *eowl.State[*AppState],
	auth *eowl.Auth[*Claims],
) (Profile, error) {
	return st.Data.FindProfile(c.Request.Context(), auth.Data.UserID)
}))
```

## Built-in Extractors & Responses

| Category | Types / Helpers |
| :--- | :--- |
| **Extractors** | `Path[T]`, `Query[T]`, `Header[T]`, `JSON[T]`, `OptionalJSON[T]`, `Form[T]`, `File[T]`, `Auth[T]`, `State[T]` (plus any custom type implementing `eowl.Extractor`) |
| **Lifecycle** | `Defaulter` (`Default()`) runs before binding; `Validator` (`Validate() error`) runs after binding |
| **Responses** | Any JSON value `(Res, error)`, `HTML` / `HTMLTemplate`, `Redirect`, `NoContent`, `Raw`, `NewStatusError`, `CustomResponse`, or `WithResponder(...)` |

## Runnable Examples

- [example/stdhttp](example/stdhttp/main.go) (`net/http` + `eowlhttp`)
- [example/gin](example/gin/main.go) (`Gin` + `eowlgin`)
- [example/echo](example/echo/main.go) (`Echo` + `eowlecho`)
- [example/hertz](example/hertz/main.go) (`Hertz` + `eowlhertz`)
- [example/request-meta](example/request-meta/main.go) (custom extractor reading native `*http.Request` via `Unwrap`)
- [example/singleton-client](example/singleton-client/main.go) (custom extractor injecting a singleton dependency via `WithState`)
