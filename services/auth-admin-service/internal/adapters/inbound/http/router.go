package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-playground/validator/v10"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/service"
)

type handlers struct {
	auth     *service.AuthService
	gates    *service.GateService
	staff    *service.StaffService
	validate *validator.Validate
	log      *slog.Logger
}

func NewRouter(auth *service.AuthService, gates *service.GateService, staff *service.StaffService, verifier *jwtauth.Verifier, log *slog.Logger) http.Handler {
	h := handlers{auth: auth, gates: gates, staff: staff, validate: validator.New(), log: log}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, h.accessLog)
	r.Get("/healthz", h.endpoint(http.StatusOK, func(*http.Request) (any, error) { return map[string]string{"status": "ok"}, nil }))
	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/otp/request", h.endpoint(http.StatusNoContent, h.requestOTP))
		r.Post("/auth/otp/verify", h.endpoint(http.StatusOK, h.verifyOTP))
		r.Post("/auth/google", h.endpoint(http.StatusOK, h.google))
		r.Post("/auth/refresh", h.endpoint(http.StatusOK, h.refresh))
		r.Post("/auth/logout", h.endpoint(http.StatusNoContent, h.logout))
		r.Group(func(r chi.Router) {
			r.Use(verifier.Middleware)
			r.Get("/auth/me", h.endpoint(http.StatusOK, h.me))
			r.Post("/gates/kyc-upload-url", h.endpoint(http.StatusOK, h.upload))
			r.Post("/gates", h.endpoint(http.StatusCreated, h.register))
			r.With(jwtauth.RequireRoles(string(domain.GateOwner))).Post("/gates/{gateID}/staff", h.endpoint(http.StatusCreated, h.createStaff))
			r.With(jwtauth.RequireRoles(string(domain.GateOwner), string(domain.SuperAdmin))).Post("/gates/{gateID}/staff/{userID}/revoke", h.endpoint(http.StatusNoContent, h.revokeStaff))
			r.Route("/admin/gates", func(r chi.Router) {
				r.Use(jwtauth.RequireRoles(string(domain.SuperAdmin)))
				r.Get("/", h.endpoint(http.StatusOK, h.listGates))
				r.Post("/{gateID}/approve", h.endpoint(http.StatusNoContent, h.reviewGate))
			})
		})
	})
	return r
}

func (h *handlers) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := middleware.GetReqID(r.Context())
		w.Header().Set("X-Request-ID", id)
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		h.log.InfoContext(r.Context(), "http request", "request_id", id, "method", r.Method, "route", chi.RouteContext(r.Context()).RoutePattern(), "status", ww.Status(), "duration", time.Since(start))
	})
}

func (h *handlers) endpoint(status int, fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		value, err := fn(r)
		code := status
		if err != nil {
			code = errorStatus(err)
			if code == http.StatusInternalServerError {
				h.log.ErrorContext(r.Context(), "request failed", "request_id", middleware.GetReqID(r.Context()), "error", err)
			}
			value = map[string]string{"error": http.StatusText(code)}
		}
		w.Header().Set("Cache-Control", "no-store")
		if value != nil {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(code)
		if value != nil {
			if err := json.NewEncoder(w).Encode(value); err != nil {
				h.log.WarnContext(r.Context(), "writing response failed", "request_id", middleware.GetReqID(r.Context()), "error", err)
			}
		}
	}
}

func errorStatus(err error) int {
	switch {
	case errors.Is(err, domain.ErrInvalid):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func actor(r *http.Request) string {
	claims, _ := jwtauth.FromContext(r.Context())
	return claims.Subject
}
