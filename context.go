package eowl

// Context is the minimal contract bridging underlying HTTP engines (net/http, Gin, Echo, Hertz)
// with eowl extractors and responders. Request binding is delegated directly to each
// framework's native binder.
type Context interface {
	BindPath(dst any) error
	BindQuery(dst any) error
	BindHeader(dst any) error
	BindJSON(dst any) error
	BindForm(dst any) error
	BindFile(dst any) error

	// Header returns the first request header value for name (case-insensitive), or "".
	Header(name string) string
	// Cookie returns the named request cookie value, or an error (typically http.ErrNoCookie) if absent.
	Cookie(name string) (string, error)

	// Get looks up key in framework-native KV storage, falling back to standard context.Context.Value(key).
	Get(key any) (any, bool)
	// Set stores key/val in framework-native KV storage.
	Set(key any, val any)

	// SetHeader sets a response header, replacing any existing values.
	SetHeader(key, value string)
	// AddHeader appends a response header value.
	AddHeader(key, value string)
	// WriteStatus writes the HTTP status code.
	WriteStatus(code int)
	// WriteBytes writes status code, optional contentType, and body bytes.
	WriteBytes(code int, contentType string, data []byte) error
	// Redirect sends an HTTP redirect response to location with the given status code.
	Redirect(code int, location string) error
	// RenderHTML renders the named HTML template with data using the underlying engine renderer.
	RenderHTML(code int, name string, data any) error
	// Abort signals the underlying middleware chain to stop executing subsequent handlers.
	Abort()

	// Native returns the underlying framework context for adapter Unwrap escape hatches.
	Native() any
}

// JSONWriter is an optional fast-path interface implemented by framework adapters (Gin, Echo, Hertz)
// so Engine / DefaultResponder can write JSON directly through the framework's native serializer.
type JSONWriter interface {
	WriteJSON(code int, v any) error
}
