package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestRequestID(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []string
		keep   bool
	}{
		{name: "forwarded", values: []string{"gateway-abc_123.1"}, keep: true},
		{name: "missing"},
		{name: "invalid", values: []string{"invalid\nheader"}},
		{name: "too long", values: []string{strings.Repeat("a", 65)}},
		{name: "ambiguous", values: []string{"request-a", "request-b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header[http.CanonicalHeaderKey(RequestIDHeader)] = tc.values
			response := httptest.NewRecorder()
			RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id := GetRequestID(r.Context())
				if tc.keep {
					if id != tc.values[0] {
						t.Fatalf("forwarded ID changed: %q", id)
					}
				} else if parsed, err := uuid.Parse(id); err != nil || parsed.Version() != 7 {
					t.Fatalf("expected UUIDv7, got %q", id)
				}
				if w.Header().Get(RequestIDHeader) != id {
					t.Fatal("response and context IDs differ")
				}
			})).ServeHTTP(response, req)
		})
	}
}

func TestDecodeJSON(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"name":"Alice"}  `,
		`{"name":"Alice","token-secret":"secret-value"}`,
		`{"name":2}`, `{"name":`, `{} {}`, `{} #`, `null`, `[]`, "{\"name\":\"\xff\"}", "",
	} {
		t.Run(body, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			var input struct {
				Name string `json:"name"`
			}
			err := DecodeJSON(req, &input)
			if body == `{}` || body == `{"name":"Alice"}  ` {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var app *AppError
			if !errors.As(err, &app) || app.Code != "INVALID_JSON" || app.HTTPStatus != 400 || strings.Contains(app.Error(), "secret") {
				t.Fatalf("incorrect JSON error: %v", err)
			}
		})
	}
}

func serve(t *testing.T, handler http.HandlerFunc) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var log bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&log, nil))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(RequestIDHeader, "test-request")
	w := httptest.NewRecorder()
	RequestID(Recoverer(logger)(handler)).ServeHTTP(w, req)
	return w, log.String()
}

func envelope(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]json.RawMessage {
	t.Helper()
	if w.Code != status || w.Header().Get("Content-Type") != "application/json; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected HTTP response: %d %v", w.Code, w.Header())
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if string(result["meta"]) != `{"request_id":"test-request"}` {
		t.Fatalf("incorrect response metadata: %s", result["meta"])
	}
	return result
}

func TestWriteJSON(t *testing.T) {
	w, logs := serve(t, func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, r, http.StatusOK, "Done.", nil)
	})
	result := envelope(t, w, 200)
	if string(result["success"]) != "true" || string(result["message"]) != `"Done."` || string(result["data"]) != "null" || result["error"] != nil || logs != "" {
		t.Fatalf("unexpected success response: %s", w.Body.String())
	}
}

func TestWriteError(t *testing.T) {
	secret := errors.New("password=pw123 otp=987654 Bearer token123 https://example.com/?X-Amz-Signature=signed123")
	expected := BadRequest("VALIDATION_ERROR", "Check the highlighted fields.", map[string]string{"phone": "Enter a valid phone number."})
	expected.InternalErr = secret
	w, logs := serve(t, func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, fmt.Errorf("validate form: %w", expected))
	})
	result := envelope(t, w, 400)
	var public AppError
	if err := json.Unmarshal(result["error"], &public); err != nil {
		t.Fatal(err)
	}
	if string(result["success"]) != "false" || public.Code != expected.Code || public.Message != expected.Message ||
		public.Details["phone"] != expected.Details["phone"] || result["data"] != nil {
		t.Fatalf("unexpected client error: %s", w.Body.String())
	}
	if !errors.Is(expected, secret) || !strings.Contains(logs, `"level":"WARN"`) || !strings.Contains(logs, `"request_id":"test-request"`) ||
		strings.Contains(logs+w.Body.String(), "pw123") {
		t.Fatalf("unexpected error chain or log: %s", logs)
	}
}

type driverError struct{}

func (driverError) Error() string    { return "SQL SELECT password WHERE token = token-123" }
func (driverError) SQLState() string { return "23514" }

func TestInternalErrorAndPanic(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		logText []string
		status  int
	}{
		{"unknown", func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, r, Wrap("update user", errors.Join(fmt.Errorf("connection: %w", driverError{}), errors.New("otp-123"))))
		}, []string{"update user", "driverError", "23514", "errors.joinError"}, 500},
		{"explicit", func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, r, &AppError{HTTPStatus: 503, Code: "SQL_FAILURE", Message: "token-123", InternalErr: driverError{}})
		}, []string{"driverError", "23514"}, 503},
		{"encoding", func(w http.ResponseWriter, r *http.Request) {
			WriteJSON(w, r, 200, "Done.", func() {})
		}, []string{"encode success response"}, 500},
		{"panic", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1")
			panic("otp-123")
		}, []string{`"stack":`, "recover HTTP handler panic"}, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, logs := serve(t, tc.handler)
			result := envelope(t, w, tc.status)
			if string(result["success"]) != "false" || string(result["error"]) != `{"code":"INTERNAL_ERROR","message":"An unexpected error occurred."}` {
				t.Fatalf("unexpected internal error: %s", w.Body.String())
			}
			if strings.Count(logs, `"level":"ERROR"`) != 1 || !strings.Contains(logs, `"request_id":"test-request"`) {
				t.Fatalf("expected one correlated error log: %s", logs)
			}
			for _, value := range tc.logText {
				if !strings.Contains(logs, value) {
					t.Fatalf("log missing %q: %s", value, logs)
				}
			}
			for _, secret := range []string{"token-123", "otp-123", "SELECT password"} {
				if strings.Contains(logs+w.Body.String(), secret) {
					t.Fatalf("secret appeared in logs or response: %q", secret)
				}
			}
			if w.Header().Get("Content-Length") != "" {
				t.Fatal("stale Content-Length on error response")
			}
		})
	}
}

func TestRecovererAfterCommit(t *testing.T) {
	w, logs := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("existing body"))
		panic("private value")
	})
	if w.Code != http.StatusAccepted || w.Body.String() != "existing body" || !strings.Contains(logs, `"stack":`) {
		t.Fatalf("committed response changed: %d %q %s", w.Code, w.Body.String(), logs)
	}
}
