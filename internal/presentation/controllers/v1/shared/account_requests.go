package shared

import (
	"zedlancer/backend/internal/application/usecase"
)

type VerifyOTPRequest struct {
	Phone string `json:"phone" example:"09123456789" validate:"required"`
	OTP   string `json:"otp" example:"123456" validate:"required" minLength:"6" maxLength:"6"`
} // @name general.VerifyOTPRequest

func (r VerifyOTPRequest) Input() usecase.VerifySignupOTP {
	return usecase.VerifySignupOTP{
		Phone: r.Phone,
		OTP:   r.OTP,
	}
}

type LoginRequest struct {
	Phone    string `json:"phone" example:"09123456789" validate:"required"`
	Password string `json:"password" example:"choose-a-private-password" format:"password" validate:"required"`
} // @name general.LoginRequest

func (r LoginRequest) Input() usecase.LoginJobSeeker {
	return usecase.LoginJobSeeker{
		Phone:    r.Phone,
		Password: r.Password,
	}
}

type ResendOTPRequest struct {
	Phone string `json:"phone" example:"09123456789" validate:"required"`
} // @name general.ResendOTPRequest
