package models

import (
	"time"

	"zedlancer/backend/internal/domain/enums"
	"zedlancer/backend/internal/domain/valueobjects"
)

type SignupReviewModel struct {
	TrackingCode       *string `gorm:"size:35;uniqueIndex"`
	CorrectionAttempts int     `gorm:"not null;default:0"`
	SignupSubmittedAt  *time.Time
	FieldIssues        []valueobjects.SignupFieldIssue       `gorm:"serializer:json;type:jsonb"`
	CorrectionHistory  []valueobjects.SignupCorrectionReview `gorm:"serializer:json;type:jsonb"`
}

type CancelledSignupModel struct {
	TrackingCode string                          `gorm:"primaryKey;size:35"`
	Role         enums.AccountRole               `gorm:"size:24;not null"`
	Status       valueobjects.SignupReviewStatus `gorm:"serializer:json;type:jsonb;not null"`
	CreatedAt    time.Time
}

func (CancelledSignupModel) TableName() string { return "cancelled_signups" }
