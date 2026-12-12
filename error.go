package eowl

import (
	"errors"
	"fmt"
	"net/http"
)

var (
	// ErrUnauthorized indicates missing authentication context in Auth extraction.
	ErrUnauthorized = errors.New("unauthorized: missing auth context")
	// ErrAuthTypeMismatch indicates the value stored under AuthKey did not match expected type T.
	ErrAuthTypeMismatch = errors.New("internal server error: auth claims type mismatch")
	// ErrStateNotConfigured indicates State[T] was used without configuring Engine state via WithState.
	ErrStateNotConfigured = errors.New("internal server error: engine state is not configured")
	// ErrStateTypeMismatch indicates the Engine state configured via WithState did not match expected type T.
	ErrStateTypeMismatch = errors.New("internal server error: state type mismatch")
	// ErrEmptyBody indicates a required JSON body was empty.
	ErrEmptyBody = errors.New("request body is empty")
	// ErrNoTemplateRenderer indicates RenderHTML was called without a configured template renderer.
	ErrNoTemplateRenderer = errors.New("html template renderer is not configured")
)

// StatusCoder can be implemented by errors to specify an HTTP status code.
type StatusCoder interface {
	HTTPStatus() int
}

// ExtractError represents a failure during parameter extraction, binding, or validation.
type ExtractError struct {
	Status int
	Source string
	Err    error
}

// Error implements the error interface.
func (e *ExtractError) Error() string {
	if e == nil {
		return ""
	}
	if e.Source != "" && e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Source, e.Err)
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return http.StatusText(e.HTTPStatus())
}

// Unwrap exposes the underlying extraction or validation error.
func (e *ExtractError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// HTTPStatus returns the HTTP status code associated with this error, defaulting to 400 Bad Request.
func (e *ExtractError) HTTPStatus() int {
	if e != nil && e.Status > 0 {
		return e.Status
	}
	return http.StatusBadRequest
}

// NewStatusError wraps err with an explicit HTTP status code.
func NewStatusError(status int, err error) error {
	return &statusError{status: status, err: err}
}

type statusError struct {
	status int
	err    error
}

func (e *statusError) Error() string {
	if e.err != nil {
		return e.err.Error()
	}
	return http.StatusText(e.status)
}

func (e *statusError) Unwrap() error {
	return e.err
}

func (e *statusError) HTTPStatus() int {
	if e.status > 0 {
		return e.status
	}
	return http.StatusInternalServerError
}
