package entities

import "time"

type PassportEmployer struct {
	EmployerName     string `json:"employer_name"`
	OrganizationName string `json:"organization_name,omitempty"`
}

type PassportCollaboration struct {
	PassportProject
	PassportEmployer
	StartsOn            string `json:"starts_on" format:"date"`
	EndsOn              string `json:"ends_on,omitempty" format:"date"`
	DurationDays        *int   `json:"duration_days,omitempty"`
	DeliveredOn         string `json:"delivered_on,omitempty" format:"date"`
	DeliveryDelayDays   *int   `json:"delivery_delay_days,omitempty"`
	RevisionCount       int    `json:"revision_count"`
	ExtensionCount      int    `json:"extension_count"`
	CertificateIncluded bool   `json:"certificate_included"`
}

type PassportCollaborationPage struct {
	Items  []PassportCollaboration `json:"items"`
	Total  int64                   `json:"total"`
	Limit  int                     `json:"limit"`
	Offset int                     `json:"offset"`
}

type PassportEmployerReview struct {
	PassportEmployer
	ContractID      uint64         `json:"contract_id"`
	Title           string         `json:"title"`
	OpportunityType JobPostingType `json:"opportunity_type"`
	Score           int            `json:"score"`
	Comment         string         `json:"comment"`
	CreatedAt       time.Time      `json:"created_at"`
}

type PassportEmployerReviewPage struct {
	Items  []PassportEmployerReview `json:"items"`
	Total  int64                    `json:"total"`
	Limit  int                      `json:"limit"`
	Offset int                      `json:"offset"`
}
