package shared

import "time"

type OTPResponse struct {
	Message     string `json:"message" example:"OTP sent"`
	ExpiresIn   int    `json:"expires_in" example:"300"`
	ResendAfter int    `json:"resend_after" example:"60"`
} // @name general.OTPResponse

type SignupIdentity struct {
	ID        uint64    `json:"id" example:"1"`
	FirstName string    `json:"first_name" example:"علی"`
	LastName  string    `json:"last_name" example:"رضایی"`
	Phone     string    `json:"phone" example:"09123456789"`
	CreatedAt time.Time `json:"created_at"`
}

type AccessTokenResponse struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type" example:"Bearer"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type DocumentURLResponse struct {
	URL       string `json:"url"`
	ExpiresIn int    `json:"expires_in" example:"300"`
} // @name general.DocumentURLResponse
