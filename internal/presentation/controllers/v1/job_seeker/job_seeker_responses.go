package jobseeker

import (
	"time"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/presentation/controllers/v1/shared"
)

type SignupOptionsResponse struct {
	Cities    []enums.City     `json:"cities" swaggertype:"array,string"`
	Interests []enums.Interest `json:"interests"`
	Genders   []enums.Gender   `json:"genders"`
} // @name general.SignupOptionsResponse

type JobSeekerIdentity struct {
	shared.SignupIdentity
	valueobjects.AdminReview
	valueobjects.JobSeekerApproval
	ParentID           *uint64 `json:"parent_id,omitempty"`
	ParentRelationship string  `json:"parent_relationship,omitempty"`
} // @name general.JobSeekerIdentity

type SignupResponse struct {
	TrackingCode string            `json:"tracking_code,omitempty"`
	Data         JobSeekerIdentity `json:"data"`
} // @name general.SignupResponse
func IdentityFromJobSeeker(seeker *entities.JobSeeker) JobSeekerIdentity {
	approval, _ := seeker.ApprovalAt(time.Now())
	review := seeker.AdminReview
	if review.AdminApprovalStatus == "" {
		review.AdminApprovalStatus = enums.AdminReviewPending
	}
	return JobSeekerIdentity{SignupIdentity: shared.SignupIdentity{ID: seeker.ID, FirstName: seeker.FirstName, LastName: seeker.LastName, Phone: seeker.Phone, CreatedAt: seeker.CreatedAt}, ParentID: seeker.ParentID, ParentRelationship: seeker.ParentRelationship, AdminReview: review, JobSeekerApproval: approval}
}

type LoginResponse struct {
	shared.AccessTokenResponse
	Data JobSeekerIdentity `json:"data"`
} // @name general.LoginResponse
