package eowl

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Responder serializes normal results and errors onto Context.
type Responder interface {
	RespondOK(ctx Context, data any) error
	RespondError(ctx Context, err error) error
}

// CustomResponse allows a return value (or error) to take full control over writing the HTTP response.
type CustomResponse interface {
	WriteResponse(ctx Context) error
}

// HTMLResponse writes raw HTML or renders an HTML template. It also implements error
// so it can be returned directly or via wrapped errors.
type HTMLResponse struct {
	Code       int
	Body       string
	Template   string
	Data       any
	IsTemplate bool
}

// Error implements error for compatibility with error-channel wrappers.
func (h *HTMLResponse) Error() string {
	if h == nil {
		return ""
	}
	if h.IsTemplate || h.Template != "" {
		return h.Template
	}
	return h.Body
}

// WriteResponse renders the HTML response onto ctx.
func (h *HTMLResponse) WriteResponse(ctx Context) error {
	code := h.Code
	if code <= 0 {
		code = http.StatusOK
	}
	if h.IsTemplate || h.Template != "" {
		return ctx.RenderHTML(code, h.Template, h.Data)
	}
	return ctx.WriteBytes(code, "text/html; charset=utf-8", []byte(h.Body))
}

// HTML constructs a 200 OK raw HTML response.
func HTML(body string) *HTMLResponse {
	return &HTMLResponse{Code: http.StatusOK, Body: body}
}

// HTMLStatus constructs a raw HTML response with a custom status code.
func HTMLStatus(code int, body string) *HTMLResponse {
	return &HTMLResponse{Code: code, Body: body}
}

// HTMLTemplate constructs a 200 OK template-rendered HTML response.
func HTMLTemplate(name string, data any) *HTMLResponse {
	return &HTMLResponse{Code: http.StatusOK, Template: name, Data: data, IsTemplate: true}
}

// HTMLTemplateStatus constructs a template-rendered HTML response with a custom status code.
func HTMLTemplateStatus(code int, name string, data any) *HTMLResponse {
	return &HTMLResponse{Code: code, Template: name, Data: data, IsTemplate: true}
}

// RedirectResponse issues an HTTP redirect. It also implements error.
type RedirectResponse struct {
	Code     int
	Location string
}

// Error implements error.
func (r *RedirectResponse) Error() string {
	if r == nil {
		return ""
	}
	return r.Location
}

// WriteResponse performs the redirect on ctx.
func (r *RedirectResponse) WriteResponse(ctx Context) error {
	code := r.Code
	if code <= 0 {
		code = http.StatusFound
	}
	return ctx.Redirect(code, r.Location)
}

// Redirect constructs a 302 Found redirect response.
func Redirect(location string) *RedirectResponse {
	return &RedirectResponse{Code: http.StatusFound, Location: location}
}

// RedirectStatus constructs a redirect response with a custom status code.
func RedirectStatus(code int, location string) *RedirectResponse {
	return &RedirectResponse{Code: code, Location: location}
}

// NoContentResponse writes an HTTP 204 No Content response. It also implements error.
type NoContentResponse struct {
	Code int
}

// Error implements error.
func (n *NoContentResponse) Error() string {
	return http.StatusText(http.StatusNoContent)
}

// WriteResponse writes the empty status response onto ctx.
func (n *NoContentResponse) WriteResponse(ctx Context) error {
	code := n.Code
	if code <= 0 {
		code = http.StatusNoContent
	}
	ctx.WriteStatus(code)
	return nil
}

// NoContent constructs a 204 No Content response.
func NoContent() *NoContentResponse {
	return &NoContentResponse{Code: http.StatusNoContent}
}

// RawResponse writes an arbitrary status, content type, and payload. It also implements error.
type RawResponse struct {
	Code        int
	ContentType string
	Body        []byte
}

// Error implements error.
func (r *RawResponse) Error() string {
	if r == nil {
		return ""
	}
	return string(r.Body)
}

// WriteResponse writes the raw bytes onto ctx.
func (r *RawResponse) WriteResponse(ctx Context) error {
	code := r.Code
	if code <= 0 {
		code = http.StatusOK
	}
	return ctx.WriteBytes(code, r.ContentType, r.Body)
}

// Raw constructs a raw byte response.
func Raw(code int, contentType string, body []byte) *RawResponse {
	return &RawResponse{Code: code, ContentType: contentType, Body: body}
}

// DefaultResponder is the built-in REST-style responder using native JSONWriter or encoding/json.
type DefaultResponder struct{}

type defaultErrorBody struct {
	Error string `json:"error"`
}

// RespondOK writes data as 200 OK JSON.
func (r *DefaultResponder) RespondOK(ctx Context, data any) error {
	if jw, ok := ctx.(JSONWriter); ok {
		return jw.WriteJSON(http.StatusOK, data)
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return ctx.WriteBytes(http.StatusOK, "application/json; charset=utf-8", b)
}

// RespondError writes err as JSON with status derived from StatusCoder (default 500).
func (r *DefaultResponder) RespondError(ctx Context, err error) error {
	ctx.Abort()
	status := http.StatusInternalServerError
	var sc StatusCoder
	if errors.As(err, &sc) {
		if code := sc.HTTPStatus(); code > 0 {
			status = code
		}
	}
	body := defaultErrorBody{Error: err.Error()}
	if jw, ok := ctx.(JSONWriter); ok {
		return jw.WriteJSON(status, body)
	}
	b, marshalErr := json.Marshal(body)
	if marshalErr != nil {
		return ctx.WriteBytes(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte(err.Error()))
	}
	return ctx.WriteBytes(status, "application/json; charset=utf-8", b)
}
