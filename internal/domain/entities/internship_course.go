package entities

import (
	"time"

	"zedlancer/backend/internal/domain/enums"
)

type InternshipEnrollment struct {
	PostingID       uint64              `json:"posting_id"`
	ContractID      uint64              `json:"contract_id"`
	Title           string              `json:"title"`
	JobSeekerID     uint64              `json:"job_seeker_id"`
	FirstName       string              `json:"first_name"`
	LastName        string              `json:"last_name"`
	Status          WorkAgreementStatus `json:"status"`
	StartsAt        time.Time           `json:"starts_at"`
	EndsAt          *time.Time          `json:"ends_at,omitempty"`
	ProgressPercent int                 `json:"progress_percent"`
}

type InternshipEnrollmentPage struct {
	Data   []InternshipEnrollment `json:"data"`
	Total  int64                  `json:"total"`
	Limit  int                    `json:"limit"`
	Offset int                    `json:"offset"`
}

type InternshipActivityInput struct {
	PeriodStart     string `json:"period_start" binding:"required,datetime=2006-01-02" format:"date"`
	PeriodEnd       string `json:"period_end" binding:"required,datetime=2006-01-02" format:"date"`
	Activities      string `json:"activities" binding:"required,max=5000"`
	Learnings       string `json:"learnings,omitempty" binding:"max=5000"`
	ProgressPercent *int   `json:"progress_percent" binding:"required,min=0,max=100"`
	Feedback        string `json:"feedback,omitempty" binding:"max=5000"`
}

type InternshipActivity struct {
	ID uint64 `json:"id"`
	InternshipActivityInput
	AuthorRole enums.AccountRole `json:"author_role"`
	AuthorID   uint64            `json:"author_id"`
	CreatedAt  time.Time         `json:"created_at"`
}
