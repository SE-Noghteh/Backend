package entities

import "time"

type JobApplicationStatus string

const (
	JobApplicationPending     JobApplicationStatus = "pending"
	JobApplicationNegotiating JobApplicationStatus = "negotiating"
	JobApplicationRejected    JobApplicationStatus = "rejected"
	JobApplicationClosed      JobApplicationStatus = "closed"
	JobApplicationSelected    JobApplicationStatus = "selected"
)

type JobApplicationDecision string

const (
	ApproveJobApplication JobApplicationDecision = "approve"
	RejectJobApplication  JobApplicationDecision = "reject"
)

type JobApplication struct {
	ID             uint64               `json:"id"`
	JobPostingID   uint64               `json:"job_posting_id"`
	JobSeekerID    uint64               `json:"job_seeker_id"`
	ContractID     uint64               `json:"contract_id,omitempty" gorm:"-:migration;->"`
	ContractStatus WorkAgreementStatus  `json:"contract_status,omitempty" gorm:"-:migration;->"`
	ClosedReason   string               `json:"closed_reason,omitempty"`
	Message        string               `json:"message"`
	Status         JobApplicationStatus `json:"status"`
	CreatedAt      time.Time            `json:"created_at"`
	UpdatedAt      time.Time            `json:"updated_at"`
}

type JobSeekerJobApplication struct {
	JobApplication
	JobPostingTitle string `json:"job_posting_title"`
}

type EmployerJobApplication struct {
	JobApplication
	JobPostingTitle string `json:"job_posting_title"`
	FirstName       string `json:"first_name"`
	LastName        string `json:"last_name"`
	MatchPercent    *int   `json:"match_percent" minimum:"0" maximum:"100" extensions:"x-nullable"`
}

type JobApplicationFilters struct {
	JobPostingID uint64               `form:"job_posting_id" binding:"max=9223372036854775807"`
	Status       JobApplicationStatus `form:"status"`
	Sort         string               `form:"sort" binding:"omitempty,oneof=newest best_match"`
	Limit        int                  `form:"limit,default=20" binding:"min=1,max=100"`
	Offset       int                  `form:"offset" binding:"min=0"`
}

type JobApplicationPage struct {
	Data   []EmployerJobApplication `json:"data"`
	Total  int64                    `json:"total"`
	Limit  int                      `json:"limit"`
	Offset int                      `json:"offset"`
}

type JobSeekerJobApplicationFilters struct {
	JobPostingID uint64               `form:"job_posting_id" binding:"max=9223372036854775807"`
	Status       JobApplicationStatus `form:"status"`
	Limit        int                  `form:"limit,default=20" binding:"min=1,max=100"`
	Offset       int                  `form:"offset" binding:"min=0"`
}

type JobSeekerJobApplicationPage struct {
	Data   []JobSeekerJobApplication `json:"data"`
	Total  int64                     `json:"total"`
	Limit  int                       `json:"limit"`
	Offset int                       `json:"offset"`
}
