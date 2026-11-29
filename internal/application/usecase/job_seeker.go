package usecase

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

type SignupJobSeeker struct {
	FirstName         string                  `json:"first_name"`
	LastName          string                  `json:"last_name"`
	NationalCode      string                  `json:"national_code"`
	Province          enums.Province          `json:"province"`
	City              enums.City              `json:"city"`
	Address           string                  `json:"address"`
	PostalCode        string                  `json:"postal_code"`
	BirthDate         valueobjects.JalaliDate `json:"birth_date"`
	Gender            enums.Gender            `json:"gender"`
	Interests         []enums.Interest        `json:"interests"`
	Phone             string                  `json:"-"`
	Password          string                  `json:"-"`
	IdentityDocument  ports.UploadFile        `json:"-"`
	VerificationVideo ports.UploadFile        `json:"-"`
}

type VerifySignupOTP struct {
	Phone string
	OTP   string
}

type JobSeekerService interface {
	RequestOTP(context.Context, string) error
	Signup(context.Context, SignupJobSeeker) error
	VerifyOTP(context.Context, VerifySignupOTP) (*entities.JobSeeker, error)
	VideoURL(context.Context, uint64) (string, error)
	RequestPhoneChange(context.Context, uint64, string) error
	VerifyPhoneChange(context.Context, uint64, VerifySignupOTP) (*entities.JobSeeker, error)
	DeleteAccount(context.Context, uint64, string) error
}
