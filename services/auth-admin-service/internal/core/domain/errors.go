package domain

import (
	"net/http"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
)

var (
	ErrUnauthorized = httpx.Unauthorized()
	ErrForbidden    = httpx.Forbidden()
	ErrNotFound     = httpx.NotFound()
	ErrConflict     = httpx.Conflict("CONFLICT", "The requested change conflicts with the current state.", nil)

	ErrOTPInvalid = &httpx.AppError{HTTPStatus: http.StatusUnauthorized, Code: "OTP_INVALID_OR_EXPIRED", Message: "Enter a valid sign-in code or request a new one.", Details: map[string]string{
		"code": "The sign-in code is invalid or expired.",
	}}
	ErrOTPRateLimited = httpx.TooManyRequests("OTP_RATE_LIMITED", "Too many sign-in code requests or attempts. Try again later.")
	ErrPhoneExists    = httpx.Conflict("PHONE_ALREADY_EXISTS", "This phone number is already in use.", map[string]string{
		"phone": "Use a different phone number.",
	})
	ErrInvalidAvatarKey = httpx.BadRequest("INVALID_AVATAR_KEY", "Use an avatar key issued for your account.", map[string]string{
		"avatar_object_key": "Request an avatar upload URL for your account.",
	})
	ErrInvalidKYCKey = httpx.BadRequest("INVALID_KYC_KEY", "Use a KYC object key issued for your account.", map[string]string{
		"kyc_object_key": "Request a KYC upload URL for your account.",
	})
	ErrStaffGateConflict = httpx.Conflict("STAFF_GATE_CONFLICT", "This account is already associated with another gate.", map[string]string{
		"email": "Use an account eligible for this gate.",
	})
)

func Validation(details map[string]string) *httpx.AppError {
	return httpx.BadRequest("VALIDATION_ERROR", "Check the highlighted fields.", details)
}

func ValidationField(field, message string) *httpx.AppError {
	return Validation(map[string]string{field: message})
}
