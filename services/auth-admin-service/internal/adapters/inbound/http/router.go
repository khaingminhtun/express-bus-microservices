package httpapi

import (
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-playground/validator/v10"
	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/service"
)

var httpMethods = []string{
	http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
	http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace,
}

type handlers struct {
	auth     *service.AuthService
	profile  *service.ProfileService
	gates    *service.GateService
	staff    *service.StaffService
	validate *validator.Validate
	log      *slog.Logger
}

func NewRouter(auth *service.AuthService, profile *service.ProfileService, gates *service.GateService, staff *service.StaffService, verifier *jwtauth.Verifier, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	h := handlers{auth: auth, profile: profile, gates: gates, staff: staff, validate: validator.New(), log: log}
	r := chi.NewRouter()
	r.Use(httpx.RequestID, h.accessLog, httpx.Recoverer(log))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, httpx.NotFound())
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		path := req.URL.Path
		if req.URL.RawPath != "" {
			path = req.URL.RawPath
		}
		for _, method := range httpMethods {
			if r.Match(chi.NewRouteContext(), method, path) {
				w.Header().Add("Allow", method)
			}
		}
		httpx.WriteError(w, req, &httpx.AppError{
			HTTPStatus: http.StatusMethodNotAllowed, Code: "METHOD_NOT_ALLOWED", Message: "This HTTP method is not supported for the requested resource.",
		})
	})
	r.Get("/healthz", h.endpoint(http.StatusOK, "Service is healthy.", func(*http.Request) (any, error) { return map[string]string{"status": "ok"}, nil }))
	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/otp/request", h.endpoint(http.StatusOK, "Sign-in code requested.", h.requestOTP))
		r.Post("/auth/otp/verify", h.endpoint(http.StatusOK, "Signed in.", h.verifyOTP))
		r.Post("/auth/google", h.endpoint(http.StatusOK, "Signed in.", h.google))
		r.Post("/auth/refresh", h.endpoint(http.StatusOK, "Session refreshed.", h.refresh))
		r.Post("/auth/logout", h.endpoint(http.StatusOK, "Signed out.", h.logout))
		r.Group(func(r chi.Router) {
			r.Use(verifier.Middleware)
			r.Get("/auth/me", h.endpoint(http.StatusOK, "Profile retrieved.", h.me))
			r.Post("/auth/profile/avatar-upload-url", h.endpoint(http.StatusOK, "Avatar upload URL created.", h.avatarUpload))
			r.Patch("/auth/profile", h.endpoint(http.StatusOK, "Profile updated.", h.updateProfile))
			r.Post("/gates/kyc-upload-url", h.endpoint(http.StatusOK, "KYC upload URL created.", h.upload))
			r.Post("/gates", h.endpoint(http.StatusCreated, "Gate application submitted.", h.register))
			r.With(jwtauth.RequireRoles(string(domain.GateOwner))).Post("/gates/{gateID}/staff", h.endpoint(http.StatusCreated, "Staff assignment saved.", h.createStaff))
			r.With(jwtauth.RequireRoles(string(domain.GateOwner), string(domain.SuperAdmin))).Post("/gates/{gateID}/staff/{userID}/revoke", h.endpoint(http.StatusOK, "Staff access revoked.", h.revokeStaff))
			r.Route("/admin/gates", func(r chi.Router) {
				r.Use(jwtauth.RequireRoles(string(domain.SuperAdmin)))
				r.Get("/", h.endpoint(http.StatusOK, "Gate applications retrieved.", h.listGates))
				r.Post("/{gateID}/approve", h.endpoint(http.StatusOK, "Gate application reviewed.", h.reviewGate))
			})
		})
	})
	return r
}

func (h *handlers) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := httpx.GetRequestID(r.Context())
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		method := r.Method
		if !slices.Contains(httpMethods, method) {
			method = "OTHER"
		}
		h.log.InfoContext(r.Context(), "http request", "request_id", id, "method", method, "route", chi.RouteContext(r.Context()).RoutePattern(), "status", ww.Status(), "duration", time.Since(start))
	})
}

func (h *handlers) endpoint(status int, message string, fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		value, err := fn(r)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		httpx.WriteJSON(w, r, status, message, value)
	}
}

func actor(r *http.Request) string {
	claims, _ := jwtauth.FromContext(r.Context())
	return claims.Subject
}
