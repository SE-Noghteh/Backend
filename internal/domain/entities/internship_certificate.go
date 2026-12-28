package entities

import "time"

type InternshipCertificate struct {
	Code           string    `json:"code" gorm:"primaryKey;size:26" example:"C2JBQ75J37LIRNF6K3MQSU3L2Q"`
	ContractID     uint64    `json:"contract_id" gorm:"not null;uniqueIndex"`
	CourseTitle    string    `json:"course_title"`
	InternName     string    `json:"intern_name"`
	SupervisorName string    `json:"supervisor_name,omitempty"`
	StartsAt       time.Time `json:"starts_at"`
	EndsAt         time.Time `json:"ends_at"`
	DurationMonths int       `json:"duration_months"`
	IssuedAt       time.Time `json:"issued_at"`
}

type InternshipCertificateVerification struct {
	Code        string    `json:"code"`
	CourseTitle string    `json:"course_title"`
	IssuedAt    time.Time `json:"issued_at"`
	Valid       bool      `json:"valid" example:"true"`
}
