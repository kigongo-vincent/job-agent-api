// Package apierror carries the machine-readable code the web app branches on,
// rendered as { "error": { "code", "message", "fields" } }.
package apierror

import (
	"errors"
	"net/http"

	"go.laravel.com/middleware"
	"go.laravel.com/web"
)

// Error is a client error with a stable code, such as "token_expired".
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// With returns a copy of e carrying extra fields, such as the email a token was sent to.
func (e *Error) With(fields map[string]string) *Error {
	copied := *e
	copied.Fields = fields

	return &copied
}

func (e *Error) Error() string   { return e.Message }
func (e *Error) StatusCode() int { return e.Status }

var (
	ErrNotFound   = New(http.StatusNotFound, "not_found", "Not found.")
	ErrForbidden  = New(http.StatusForbidden, "forbidden", "You can't do that.")
	ErrNotPlanned = New(http.StatusServiceUnavailable, "not_configured", "This isn't set up on the server yet.")
)

// Respond rewrites every JSON error into the shape the web app reads.
func Respond(r *web.Request, res *web.Response, err error) *web.Response {
	if !r.ExpectsJSON() {
		return res
	}

	body := map[string]any{"code": codeOf(res.Status, err), "message": web.PublicMessage(r, err)}
	if coded, ok := errors.AsType[*Error](err); ok {
		// These are written for the user, server trouble included. Without this
		// that would only say "Server Error".
		body["message"] = coded.Message
		if coded.Fields != nil {
			body["fields"] = coded.Fields
		}
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		fields := map[string]string{}
		for _, field := range invalid.Fields {
			if len(field.Messages) > 0 {
				fields[field.Field] = field.Messages[0]
			}
		}
		body["fields"] = fields
	}

	return res.WithBody(web.JSON(map[string]any{"error": body}))
}

func codeOf(status int, err error) string {
	if coded, ok := errors.AsType[*Error](err); ok {
		return coded.Code
	}
	if errors.Is(err, middleware.ErrCSRFTokenMismatch) {
		return "csrf_mismatch"
	}

	switch status {
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusRequestEntityTooLarge:
		return "too_large"
	case http.StatusUnprocessableEntity:
		return "invalid"
	case http.StatusTooManyRequests:
		return "rate_limited"
	}
	if status >= 500 {
		return "server_error"
	}

	return "http_error"
}
