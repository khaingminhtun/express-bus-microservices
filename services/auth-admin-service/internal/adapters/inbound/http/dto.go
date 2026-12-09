package httpapi

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func (h *handlers) decode(r *http.Request, dst any) error {
	if err := httpx.DecodeJSON(r, dst); err != nil {
		return err
	}
	if err := h.validate.Struct(dst); err != nil {
		var fields validator.ValidationErrors
		if !errors.As(err, &fields) {
			return httpx.Wrap("validate request DTO", err)
		}
		details := make(map[string]string, len(fields))
		typ := reflect.TypeOf(dst).Elem()
		for _, failure := range fields {
			field, _ := typ.FieldByName(failure.StructField())
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			details[name] = validationMessage(failure)
		}
		return domain.Validation(details)
	}
	return nil
}

func validationMessage(failure validator.FieldError) string {
	switch failure.Tag() {
	case "required":
		return "This field is required."
	case "email":
		return "Enter a valid email address."
	case "len", "numeric":
		return "Enter the six-digit sign-in code."
	case "gt":
		return "Enter a number greater than zero."
	case "oneof":
		return "Choose one of: " + failure.Param() + "."
	default:
		return "Enter a valid value."
	}
}

func (h *handlers) pathID(r *http.Request, name string) (string, error) {
	id := chi.URLParam(r, name)
	if err := h.validate.Var(id, "uuid"); err != nil {
		fields := map[string]string{"gateID": "gate_id", "userID": "user_id"}
		return "", domain.ValidationField(fields[name], "Enter a valid UUID.")
	}
	return strings.ToLower(id), nil
}

type otpRequest struct {
	Email string `json:"email" validate:"required,email"`
}
type otpVerification struct {
	Email    string `json:"email" validate:"required,email"`
	Code     string `json:"code" validate:"required,len=6,numeric"`
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
}
type profileRequest struct {
	FullName        *string `json:"full_name"`
	Phone           *string `json:"phone"`
	AvatarObjectKey *string `json:"avatar_object_key"`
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
	Phone    string      `json:"phone" validate:"required"`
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

func loginDTO(login domain.Login, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"access_token": login.AccessToken, "refresh_token": login.RefreshToken,
		"is_new_user": login.IsNewUser, "roles": login.Roles, "profile_completed": login.ProfileCompleted,
	}, nil
}

func profileDTO(p domain.Profile, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": p.ID, "email": p.Email, "full_name": p.FullName, "phone": p.Phone,
		"avatar_url": p.AvatarURL, "roles": p.Roles, "gate_id": p.GateID,
		"profile_completed": p.ProfileCompleted(), "created_at": p.CreatedAt,
	}, nil
}

func userDTO(u domain.User, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": u.ID, "email": u.Email, "full_name": u.FullName, "roles": u.Roles, "phone": u.Phone,
		"gate_id": u.GateID, "is_active": u.Active,
	}, nil
}
