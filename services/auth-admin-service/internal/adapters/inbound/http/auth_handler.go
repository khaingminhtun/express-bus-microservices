package httpapi

import "net/http"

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
	return sessionDTO(h.auth.VerifyOTP(r.Context(), req.Email, req.Code, req.FullName))
}

func (h *handlers) google(r *http.Request) (any, error) {
	var req googleRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return sessionDTO(h.auth.GoogleLogin(r.Context(), req.IDToken))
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
	return userDTO(h.auth.Me(r.Context(), actor(r)))
}
