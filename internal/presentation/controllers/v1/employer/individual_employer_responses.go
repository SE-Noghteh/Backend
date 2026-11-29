package employer

import (
	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
)

type IndividualEmployerIdentity struct {
	valueobjects.EmployerReviewMetadata
	shared.SignupIdentity
	EmployerType enums.EmployerType         `json:"employer_type"`
	ReviewStatus enums.EmployerReviewStatus `json:"review_status"`
} // @name general.IndividualEmployerIdentity

type IndividualEmployerResponse struct {
	TrackingCode string                     `json:"tracking_code,omitempty"`
	Data         IndividualEmployerIdentity `json:"data"`
} // @name general.IndividualEmployerResponse

type IndividualEmployerLoginResponse struct {
	shared.AccessTokenResponse
	Data IndividualEmployerIdentity `json:"data"`
} // @name general.IndividualEmployerLoginResponse

func IdentityFromIndividualEmployer(e *entities.IndividualEmployer) IndividualEmployerIdentity {
	return IndividualEmployerIdentity{EmployerReviewMetadata: e.EmployerReviewMetadata, SignupIdentity: shared.SignupIdentity{ID: e.Employer.ID, FirstName: e.FirstName, LastName: e.LastName, Phone: e.Phone, CreatedAt: e.CreatedAt}, EmployerType: e.Employer.Type, ReviewStatus: e.ReviewStatus}
}
