package main

import (
	"errors"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/captavia/eowl"
	"github.com/captavia/eowl/adapter/eowlhttp"
)

// RequestMeta is a custom eowl.Extractor that escapes to the native *http.Request via eowlhttp.Unwrap.
type RequestMeta struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	UserAgent string `json:"user_agent,omitempty"`
	ClientIP  string `json:"client_ip"`
}

func (m *RequestMeta) Extract(ctx eowl.Context, _ *eowl.Engine) error {
	_, r := eowlhttp.Unwrap(ctx)
	if r == nil {
		return &eowl.ExtractError{
			Status: http.StatusInternalServerError,
			Source: "request_meta",
			Err:    errors.New("missing underlying *http.Request"),
		}
	}

	ip := r.RemoteAddr
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if trimmed := strings.TrimSpace(first); trimmed != "" {
			ip = trimmed
		}
	} else if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		ip = host
	}

	m.Method = r.Method
	m.Path = r.URL.Path
	m.UserAgent = r.UserAgent()
	m.ClientIP = ip
	return nil
}

type ItemPath struct {
	ID string `path:"id"`
}

type ItemResp struct {
	ID       string `json:"id"`
	ClientIP string `json:"client_ip"`
}

func newRouter() http.Handler {
	mux := http.NewServeMux()
	eng := eowl.New()

	mux.HandleFunc("GET /whoami", eowlhttp.Wrap1(eng, func(w http.ResponseWriter, r *http.Request, meta *RequestMeta) (*RequestMeta, error) {
		return meta, nil
	}))

	mux.HandleFunc("GET /items/{id}", eowlhttp.Wrap2(eng, func(w http.ResponseWriter, r *http.Request, p *eowl.Path[ItemPath], meta *RequestMeta) (ItemResp, error) {
		return ItemResp{
			ID:       p.Data.ID,
			ClientIP: meta.ClientIP,
		}, nil
	}))

	return mux
}

func main() {
	if err := http.ListenAndServe(":8080", newRouter()); err != nil {
		log.Fatal(err)
	}
}
