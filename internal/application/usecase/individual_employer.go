package usecase

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

type SignupIndividualEmployer struct {
	FirstName        string                  `json:"first_name"`
	LastName         string                  `json:"last_name"`
	FatherName       string                  `json:"father_name"`
	NationalCode     string                  `json:"national_code"`
	Gender           enums.Gender            `json:"gender"`
	BirthDate        valueobjects.JalaliDate `json:"birth_date"`
	Province         enums.Province          `json:"province"`
	City             enums.City              `json:"city"`
	Address          string                  `json:"address"`
	PostalCode       string                  `json:"postal_code"`
	BusinessName     string                  `json:"business_name"`
	BusinessActivity string                  `json:"business_activity"`
	Website          string                  `json:"website"`
	HasLegalGuardian bool                    `json:"has_legal_guardian"`
	Phone            string                  `json:"-"`
	Email            string                  `json:"email"`
	Password         string                  `json:"-"`

	IdentityDocument  ports.UploadFile  `json:"-"`
	BusinessLicense   *ports.UploadFile `json:"-"`
	VerificationVideo ports.UploadFile  `json:"-"`
}

type IndividualEmployerLoginResult struct {
	Employer    *entities.IndividualEmployer
	AccessToken *valueobjects.AccessToken
}

type IndividualEmployerService interface {
	RequestOTP(context.Context, string) error
	Signup(context.Context, SignupIndividualEmployer) error
	VerifyOTP(context.Context, VerifySignupOTP) (*entities.IndividualEmployer, error)
	Login(context.Context, string, string) (*IndividualEmployerLoginResult, error)
	Authenticate(context.Context, string) (*entities.IndividualEmployer, error)
	Logout(context.Context, string) error
	DocumentURL(context.Context, string, string) (string, error)
}
