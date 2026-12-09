package httpapi

import (
	"net/http"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func (h *handlers) upload(r *http.Request) (any, error) {
	var req uploadRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	u, err := h.gates.UploadURL(r.Context(), actor(r), req.ContentType, req.ContentLength)
	if err != nil {
		return nil, err
	}
	return map[string]string{"object_key": u.ObjectKey, "url": u.URL}, nil
}

func (h *handlers) register(r *http.Request) (any, error) {
	var req applicationRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	g, err := h.gates.Register(r.Context(), actor(r), domain.Application{Name: req.Name, Township: req.Township, Phone: req.Phone, KYCObjectKey: req.KYCObjectKey})
	if err != nil {
		return nil, err
	}
	return gateDTO(g), nil
}

func (h *handlers) createStaff(r *http.Request) (any, error) {
	gate, err := h.pathID(r, "gateID")
	if err != nil {
		return nil, err
	}
	var req staffRequest
	if err := h.decode(r, &req); err != nil {
		return nil, err
	}
	return userDTO(h.staff.Create(r.Context(), actor(r), gate, req.Email, req.FullName, req.Phone, req.Role))
}

func (h *handlers) revokeStaff(r *http.Request) (any, error) {
	gate, err := h.pathID(r, "gateID")
	if err != nil {
		return nil, err
	}
	user, err := h.pathID(r, "userID")
	if err != nil {
		return nil, err
	}
	return nil, h.staff.Revoke(r.Context(), actor(r), gate, user)
}
