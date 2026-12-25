package valueobjects

import (
	"time"
	"zedlancer/backend/internal/domain/enums"
)

type AdminReview struct {
	SignupReviewMetadata
	AdminApprovalStatus       enums.AdminReviewStatus `json:"admin_approval_status"`
	AdminReviewMessage        string                  `json:"admin_review_message,omitempty"`
	AdminReviewedAt           *time.Time              `json:"admin_reviewed_at,omitempty"`
	ExpectedCorrectionAttempt *int                    `json:"-"`
	AdminReviewedBy           string                  `json:"-"`
}

func (r AdminReview) CorrectionForAttempt(attempt int) SignupCorrectionReview {
	return SignupCorrectionReview{
		CorrectionAttempts: attempt, ReviewedAt: r.AdminReviewedAt,
		ReviewMessage: r.AdminReviewMessage, FieldIssues: r.FieldIssues,
	}
}

// EmployerReviewMetadata accompanies the employer profile's existing review_status.
type EmployerReviewMetadata struct {
	SignupReviewMetadata
	Message    string     `json:"admin_review_message,omitempty"`
	ReviewedAt *time.Time `json:"admin_reviewed_at,omitempty"`
	ReviewedBy string     `json:"-"`
}
