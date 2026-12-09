package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"unicode/utf8"
)

type responseMeta struct {
	RequestID string `json:"request_id"`
}

type successResponse struct {
	Success bool         `json:"success"`
	Message string       `json:"message"`
	Data    any          `json:"data"`
	Meta    responseMeta `json:"meta"`
}

type errorResponse struct {
	Success bool         `json:"success"`
	Error   *AppError    `json:"error"`
	Meta    responseMeta `json:"meta"`
}

// DecodeJSON decodes exactly one JSON object, rejecting unknown properties and
// trailing input. Apply an HTTP body limit before calling it.
func DecodeJSON(r *http.Request, dst any) error {
	invalid := func() *AppError {
		return BadRequest("INVALID_JSON", "Provide one valid JSON object with known fields and correctly typed values.", nil)
	}
	dec := json.NewDecoder(r.Body)
	var body json.RawMessage
	if err := dec.Decode(&body); err != nil || len(body) == 0 || body[0] != '{' || !utf8.Valid(body) {
		return invalid()
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return invalid()
	}
	strict := json.NewDecoder(bytes.NewReader(body))
	strict.DisallowUnknownFields()
	if err := strict.Decode(dst); err != nil {
		return invalid()
	}
	return nil
}

func WriteJSON(w http.ResponseWriter, r *http.Request, status int, message string, data any) {
	if status < http.StatusOK || status >= http.StatusMultipleChoices ||
		status == http.StatusNoContent || status == http.StatusResetContent {
		WriteError(w, r, Wrap("write success response", errors.New("HTTP status does not support a success envelope")))
		return
	}
	body, err := json.Marshal(successResponse{
		Success: true, Message: message, Data: data, Meta: responseMeta{GetRequestID(r.Context())},
	})
	if err != nil {
		WriteError(w, r, Wrap("encode success response", err))
		return
	}
	write(w, r, status, body)
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	writeError(w, r, err, nil)
}

func writeError(w http.ResponseWriter, r *http.Request, err error, stack []byte) {
	ctx := r.Context()
	id := GetRequestID(ctx)
	log := requestLogger(ctx)
	var public *AppError
	hasPublic := errors.As(err, &public) && public != nil
	if hasPublic && public.HTTPStatus >= http.StatusBadRequest && public.HTTPStatus < http.StatusInternalServerError {
		log.WarnContext(ctx, "request rejected", "request_id", id, "status", public.HTTPStatus, "code", public.Code)
	} else {
		safe := Internal(nil)
		if hasPublic && public.HTTPStatus >= 500 && public.HTTPStatus <= 599 {
			safe.HTTPStatus = public.HTTPStatus
		}
		public = safe
		attrs := []any{"request_id", id, "status", public.HTTPStatus, "code", public.Code, "cause", describeCause(err)}
		if len(stack) > 0 {
			attrs = append(attrs, "stack", string(stack))
		}
		log.ErrorContext(ctx, "request failed", attrs...)
	}

	if w == nil {
		return // A recovered panic may occur after the response has started.
	}
	// This envelope contains only strings, a string map, and a boolean.
	body, _ := json.Marshal(errorResponse{Error: public, Meta: responseMeta{id}})
	write(w, r, public.HTTPStatus, body)
}

func write(w http.ResponseWriter, r *http.Request, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if _, err := w.Write(append(body, '\n')); err != nil && status < http.StatusBadRequest {
		ctx := r.Context()
		requestLogger(ctx).WarnContext(ctx, "writing response failed", "request_id", GetRequestID(ctx), "cause", describeCause(err))
	}
}
