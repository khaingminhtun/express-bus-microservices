package httpx

import (
	"errors"
	"fmt"
	"net/http"
)

// AppError is a trusted application error. Populate public fields only with
// application-authored strings and field names. Never copy submitted values or
// messages returned by drivers and providers into these fields.
type AppError struct {
	HTTPStatus  int               `json:"-"`
	Code        string            `json:"code"`
	Message     string            `json:"message"`
	Details     map[string]string `json:"details,omitempty"`
	InternalErr error             `json:"-"`
}

func (e *AppError) Error() string { return e.Code + ": " + e.Message }
func (e *AppError) Unwrap() error { return e.InternalErr }

func BadRequest(code, message string, details map[string]string) *AppError {
	return &AppError{HTTPStatus: http.StatusBadRequest, Code: code, Message: message, Details: details}
}

func Unauthorized() *AppError {
	return &AppError{HTTPStatus: http.StatusUnauthorized, Code: "UNAUTHORIZED", Message: "Valid credentials are required."}
}

func Forbidden() *AppError {
	return &AppError{HTTPStatus: http.StatusForbidden, Code: "FORBIDDEN", Message: "You do not have permission to perform this action."}
}

func NotFound() *AppError {
	return &AppError{HTTPStatus: http.StatusNotFound, Code: "NOT_FOUND", Message: "The requested resource was not found."}
}

func Conflict(code, message string, details map[string]string) *AppError {
	return &AppError{HTTPStatus: http.StatusConflict, Code: code, Message: message, Details: details}
}

func TooManyRequests(code, message string) *AppError {
	return &AppError{HTTPStatus: http.StatusTooManyRequests, Code: code, Message: message}
}

func Internal(cause error) *AppError {
	return &AppError{HTTPStatus: http.StatusInternalServerError, Code: "INTERNAL_ERROR", Message: "An unexpected error occurred.", InternalErr: cause}
}

type operationError struct {
	operation string
	error
}

func (e *operationError) Unwrap() error { return errors.Unwrap(e.error) }

// Wrap adds an application-authored operation label and preserves the original
// error chain. Operation must be a fixed label with no runtime values.
func Wrap(operation string, err error) error {
	if err == nil {
		return nil
	}
	return &operationError{operation: operation, error: fmt.Errorf("%s: %w", operation, err)}
}

type causeEntry struct {
	Type      string `json:"type"`
	Operation string `json:"operation,omitempty"`
	SQLState  string `json:"sqlstate,omitempty"`
}

// Describe every wrapped cause without rendering provider-controlled text.
// SQL diagnostics expose only the five-character standardized SQLSTATE code.
func describeCause(err error) []causeEntry {
	var chain []causeEntry
	var walk func(error, int)
	walk = func(err error, depth int) {
		if err == nil || depth >= 32 || len(chain) >= 64 {
			return
		}
		entry := causeEntry{Type: fmt.Sprintf("%T", err)}
		if op, ok := err.(*operationError); ok {
			entry.Operation = op.operation
		}
		if state, ok := err.(interface{ SQLState() string }); ok {
			code := state.SQLState()
			if len(code) == 5 && validSQLState(code) {
				entry.SQLState = code
			}
		}
		chain = append(chain, entry)
		switch wrapped := err.(type) {
		case interface{ Unwrap() []error }:
			for _, cause := range wrapped.Unwrap() {
				walk(cause, depth+1)
			}
		case interface{ Unwrap() error }:
			walk(wrapped.Unwrap(), depth+1)
		}
	}
	walk(err, 0)
	return chain
}

func validSQLState(code string) bool {
	for _, char := range code {
		if (char < '0' || char > '9') && (char < 'A' || char > 'Z') {
			return false
		}
	}
	return true
}
