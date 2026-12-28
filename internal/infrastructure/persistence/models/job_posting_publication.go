package models

import "time"

// Retain the payment receipt when its posting is deleted.
type JobPostingPublicationModel struct {
	JobPostingID      uint64 `gorm:"primaryKey;autoIncrement:false"`
	Title             string
	EmployerID        uint64    `gorm:"not null;index;uniqueIndex:idx_publication_employer_request"`
	IdempotencyKey    *string   `gorm:"size:128;uniqueIndex:idx_publication_employer_request"`
	RequestHash       string    `gorm:"size:64"`
	FeeToman          int64     `gorm:"not null"`
	BalanceAfterToman int64     `gorm:"not null"`
	PublishedAt       time.Time `gorm:"not null"`
}

func (JobPostingPublicationModel) TableName() string { return "job_posting_publications" }
