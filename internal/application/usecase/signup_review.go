package usecase

import (
	"context"
	"encoding/json"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

type SignupForm struct {
	valueobjects.SignupReviewStatus
	Data         map[string]json.RawMessage `json:"data" swaggertype:"object"`
	DocumentURLs map[string]string          `json:"document_urls"`
}

type SignupCorrection struct {
	ExpectedAttempt int
	Data            map[string]json.RawMessage
	Files           map[string]*ports.UploadFile
}

type SignupReviewService interface {
	Status(context.Context, enums.AccountRole, string, string) (*valueobjects.SignupReviewStatus, error)
	Form(context.Context, enums.AccountRole, string) (*SignupForm, error)
	Resubmit(context.Context, enums.AccountRole, string, SignupCorrection) (*valueobjects.SignupReviewStatus, error)
}
