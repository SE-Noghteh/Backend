package entities

import (
	"encoding/json"
	"time"
)

// JobPosting is an employer-owned advertisement. Details carries the structured
// fields from the job-ad wizard; title and description remain searchable fields.
type JobPosting struct {
	ID          uint64                 `json:"id"`
	EmployerID  uint64                 `json:"-"`
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	Details     json.RawMessage        `json:"details,omitempty" swaggertype:"object"`
	Attachments []JobPostingAttachment `json:"-"`
	Status      string                 `json:"status"`
	CreatedAt   time.Time              `json:"created_at"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

type JobPostingAttachment struct {
	Name        string
	Key         string
	ContentType string
	Size        int64
}

type EmployerPostingFilters struct {
	OpportunityType JobPostingType `form:"opportunity_type"`
	Limit           int            `form:"limit,default=20"`
	Offset          int            `form:"offset"`
}

type EmployerPostingSummary struct {
	StartDate       string         `json:"start_date,omitempty" format:"date"`
	ID              uint64         `json:"id"`
	Title           string         `json:"title"`
	OpportunityType JobPostingType `json:"opportunity_type,omitempty"`
	Status          string         `json:"status"`
	ApplyDeadline   string         `json:"apply_deadline,omitempty"`
	PublishedAt     *time.Time     `json:"published_at,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

type EmployerPostingPage struct {
	Data   []EmployerPostingSummary `json:"data"`
	Total  int64                    `json:"total"`
	Limit  int                      `json:"limit"`
	Offset int                      `json:"offset"`
}
