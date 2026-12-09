package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/google/uuid"
)

const RequestIDHeader = "X-Request-ID"

type requestIDKey struct{}
type loggerKey struct{}

func GetRequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func requestLogger(ctx context.Context) *slog.Logger {
	if log, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok {
		return log
	}
	return slog.Default()
}

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.Header.Values(RequestIDHeader)
		var id string
		if len(values) == 1 && validRequestID(values[0]) {
			id = values[0]
		} else {
			id = uuid.Must(uuid.NewV7()).String()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// Accept short, printable correlation tokens that cannot inject log delimiters.
func validRequestID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, char := range id {
		if (char < 'A' || char > 'Z') && (char < 'a' || char > 'z') &&
			(char < '0' || char > '9') && char != '-' && char != '_' && char != '.' {
			return false
		}
	}
	return true
}

type responseState struct {
	http.ResponseWriter
	committed bool
}

func (w *responseState) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *responseState) WriteHeader(status int) {
	if status >= 200 || status == http.StatusSwitchingProtocols {
		w.committed = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseState) Write(body []byte) (int, error) {
	w.committed = true
	return w.ResponseWriter.Write(body)
}

func (w *responseState) FlushError() error {
	w.committed = true
	return http.NewResponseController(w.ResponseWriter).Flush()
}

var errPanic = errors.New("handler panic")

// Recoverer logs a stack without rendering the recovered value. Apply it
// inside RequestID so middleware and handlers share one correlated logger.
func Recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r = r.WithContext(context.WithValue(r.Context(), loggerKey{}, log))
			state := &responseState{ResponseWriter: w}
			defer func() {
				if panicValue := recover(); panicValue != nil {
					// Let the HTTP server terminate the connection when expressly requested.
					if err, ok := panicValue.(error); ok && err == http.ErrAbortHandler {
						panic(http.ErrAbortHandler)
					}
					var target http.ResponseWriter
					if !state.committed {
						target = w
						w.Header().Del("Content-Length")
						w.Header().Del("Content-Encoding")
					}
					writeError(target, r, Wrap("recover HTTP handler panic", errPanic), debug.Stack())
				}
			}()
			next.ServeHTTP(state, r)
		})
	}
}
