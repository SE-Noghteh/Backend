package valueobjects

import (
	"strings"
	"time"

	"zedlancer/backend/internal/domain/enums"
)

const MaxSignupCorrections = 5

type SignupFieldIssue struct {
	Field   string `json:"field" binding:"required"`
	Message string `json:"message" binding:"required"`
}

type SignupReviewStatus struct {
	Status               string             `json:"status" enums:"pending,needs_correction,approved,cancelled"`
	TrackingCode         string             `json:"tracking_code"`
	CreatedAt            time.Time          `json:"created_at"`
	SubmittedAt          time.Time          `json:"submitted_at"`
	ReviewedAt           *time.Time         `json:"reviewed_at,omitempty"`
	ReviewMessage        string             `json:"review_message,omitempty"`
	FieldIssues          []SignupFieldIssue `json:"field_issues"`
	CorrectionAttempts   int                `json:"correction_attempts"`
	CorrectionsRemaining int                `json:"corrections_remaining"`
	MaxCorrections       int                `json:"max_corrections"`
}

type SignupReviewMetadata struct {
	TrackingCode       string             `json:"-"`
	CorrectionAttempts int                `json:"correction_attempts"`
	FieldIssues        []SignupFieldIssue `json:"field_issues,omitempty"`
	SignupCancelled    bool               `json:"-"`
}

// SignupFields lists the data and uploaded documents accepted by the correction form.
func SignupFields(role enums.AccountRole) (fields, documents []string) {
	switch role {
	case enums.RoleJobSeeker:
		return strings.Fields("first_name last_name national_code province city address postal_code birth_date gender interests"), strings.Fields("identity_document verification_video")
	case enums.RoleParent:
		return strings.Fields("first_name last_name relationship"), strings.Fields("identity_document consent_video")
	case enums.RoleIndividualEmployer:
		return strings.Fields("first_name last_name father_name national_code gender birth_date province city address postal_code business_name business_activity website has_legal_guardian email"), strings.Fields("identity_document business_license verification_video")
	case enums.RoleLegalEmployer:
		return strings.Fields("company_name legal_entity_type company_national_id registration_number economic_code province city address postal_code representative_first_name representative_last_name representative_position representative_gender representative_national_code has_tax_file activities website requires_activity_license email"), strings.Fields("establishment_document identity_document activity_license authorization_document verification_video")
	}
	return nil, nil
}
