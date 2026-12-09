package httpapi

import (
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"net/http"
)

func (h *handlers) requestOTP(r *http.Request) (any, error) {
	var req otpRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return nil, h.auth.RequestOTP(r.Context(), req.Email)
}

func (h *handlers) verifyOTP(r *http.Request) (any, error) {
	var req otpVerification
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return loginDTO(h.auth.VerifyOTP(r.Context(), req.Email, req.Code, req.FullName, req.Phone))
}

func (h *handlers) google(r *http.Request) (any, error) {
	var req googleRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return loginDTO(h.auth.GoogleLogin(r.Context(), req.IDToken))
}

func (h *handlers) refresh(r *http.Request) (any, error) {
	var req tokenRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return sessionDTO(h.auth.Refresh(r.Context(), req.RefreshToken))
}

func (h *handlers) logout(r *http.Request) (any, error) {
	var req tokenRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return nil, h.auth.Logout(r.Context(), req.RefreshToken)
}

func (h *handlers) me(r *http.Request) (any, error) {
	return profileDTO(h.profile.Me(r.Context(), actor(r)))
}

func (h *handlers) avatarUpload(r *http.Request) (any, error) {
	var req uploadRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	upload, err := h.profile.UploadURL(r.Context(), actor(r), req.ContentType, req.ContentLength)
	if err != nil {
		return nil, err
	}
	return map[string]string{"object_key": upload.ObjectKey, "url": upload.URL}, nil
}

func (h *handlers) updateProfile(r *http.Request) (any, error) {
	var req profileRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return nil, h.profile.Update(r.Context(), actor(r), domain.ProfileUpdate{
		FullName: req.FullName, Phone: req.Phone, AvatarObjectKey: req.AvatarObjectKey,
	})
}
