package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func (h *handlers) decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return domain.ErrInvalid
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return domain.ErrInvalid
	}
	if err := h.validate.Struct(dst); err != nil {
		return domain.ErrInvalid
	}
	return nil
}

func (h *handlers) pathID(r *http.Request, name string) (string, error) {
	id := chi.URLParam(r, name)
	if err := h.validate.Var(id, "uuid"); err != nil {
		return "", domain.ErrInvalid
	}
	return id, nil
}

type otpRequest struct {
	Email string `json:"email" validate:"required,email"`
}
type otpVerification struct {
	Email    string `json:"email" validate:"required,email"`
	Code     string `json:"code" validate:"required,len=6,numeric"`
	FullName string `json:"full_name"`
}
type googleRequest struct {
	IDToken string `json:"id_token" validate:"required"`
}
type tokenRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}
type uploadRequest struct {
	ContentType   string `json:"content_type" validate:"required"`
	ContentLength int64  `json:"content_length" validate:"gt=0"`
}
type applicationRequest struct {
	Name         string `json:"name" validate:"required"`
	Township     string `json:"township" validate:"required"`
	Phone        string `json:"phone" validate:"required"`
	KYCObjectKey string `json:"kyc_object_key" validate:"required"`
}
type staffRequest struct {
	Email    string      `json:"email" validate:"required,email"`
	FullName string      `json:"full_name" validate:"required"`
	Role     domain.Role `json:"role" validate:"oneof=GATE_OFFICER DRIVER"`
}
type decisionRequest struct {
	Decision domain.Decision `json:"decision" validate:"oneof=APPROVE REJECT"`
}
type gateResponse struct {
	ID           string            `json:"id"`
	OwnerID      string            `json:"owner_user_id"`
	Name         string            `json:"name"`
	Township     string            `json:"township"`
	Phone        string            `json:"phone"`
	KYCObjectKey string            `json:"kyc_object_key"`
	Status       domain.GateStatus `json:"status"`
	ReviewedBy   string            `json:"reviewed_by,omitempty"`
	ReviewedAt   *time.Time        `json:"reviewed_at,omitempty"`
	ReadURL      string            `json:"read_url,omitempty"`
}

func gateDTO(g domain.Gate) gateResponse {
	v := gateResponse{
		ID: g.ID, OwnerID: g.OwnerID, Name: g.Name, Township: g.Township, Phone: g.Phone,
		KYCObjectKey: g.KYCObjectKey, Status: g.Status, ReviewedBy: g.ReviewedBy,
	}
	if !g.ReviewedAt.IsZero() {
		v.ReviewedAt = &g.ReviewedAt
	}
	return v
}

func sessionDTO(s domain.Session, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]string{"access_token": s.AccessToken, "refresh_token": s.RefreshToken}, nil
}

func userDTO(u domain.User, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": u.ID, "email": u.Email, "full_name": u.FullName, "role": u.Role,
		"gate_id": u.GateID, "is_active": u.Active,
	}, nil
}
