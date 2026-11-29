package usecase

import (
	"context"
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

type SignupLegalEmployer struct {
	CompanyName                string                       `json:"company_name"`
	LegalEntityType            enums.LegalEntityType        `json:"legal_entity_type"`
	CompanyNationalID          string                       `json:"company_national_id"`
	RegistrationNumber         string                       `json:"registration_number"`
	EconomicCode               string                       `json:"economic_code"`
	Province                   enums.Province               `json:"province"`
	City                       enums.City                   `json:"city"`
	Address                    string                       `json:"address"`
	PostalCode                 string                       `json:"postal_code"`
	RepresentativeFirstName    string                       `json:"representative_first_name"`
	RepresentativeLastName     string                       `json:"representative_last_name"`
	RepresentativePosition     enums.RepresentativePosition `json:"representative_position"`
	RepresentativeGender       enums.Gender                 `json:"representative_gender"`
	RepresentativeNationalCode string                       `json:"representative_national_code"`
	HasTaxFile                 bool                         `json:"has_tax_file"`
	Activities                 []enums.Interest             `json:"activities"`
	Website                    string                       `json:"website"`
	RequiresActivityLicense    bool                         `json:"requires_activity_license"`
	Phone                      string                       `json:"-"`
	Email                      string                       `json:"email"`
	Password                   string                       `json:"-"`
	EstablishmentDocument      ports.UploadFile             `json:"-"`
	IdentityDocument           ports.UploadFile             `json:"-"`
	VerificationVideo          ports.UploadFile             `json:"-"`
	ActivityLicense            *ports.UploadFile            `json:"-"`
	AuthorizationDocument      *ports.UploadFile            `json:"-"`
}

type LegalEmployerLoginResult struct {
	Employer    *entities.LegalEmployer
	AccessToken *valueobjects.AccessToken
}

type LegalEmployerService interface {
	Signup(context.Context, SignupLegalEmployer) error
	RequestOTP(context.Context, string) error
	VerifyOTP(context.Context, VerifySignupOTP) (*entities.LegalEmployer, error)
	Login(context.Context, string, string) (*LegalEmployerLoginResult, error)
	Authenticate(context.Context, string) (*entities.LegalEmployer, error)
	Logout(context.Context, string) error
	DocumentURL(context.Context, string, string) (string, error)
}
