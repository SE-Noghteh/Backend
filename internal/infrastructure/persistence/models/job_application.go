package models

import (
	"time"

	"zedlancer/backend/internal/domain/entities"
)

type JobApplicationModel struct {
	ID           uint64                        `gorm:"primaryKey;autoIncrement"`
	JobPostingID uint64                        `gorm:"not null;uniqueIndex:uq_job_application_posting_seeker"`
	JobSeekerID  uint64                        `gorm:"not null;uniqueIndex:uq_job_application_posting_seeker;index"`
	Message      string                        `gorm:"type:text;not null"`
	ClosedReason string                        `gorm:"not null;default:''"`
	Status       entities.JobApplicationStatus `gorm:"size:30;not null"`
	CreatedAt    time.Time                     `gorm:"not null"`
	UpdatedAt    time.Time                     `gorm:"not null"`
	JobPosting   JobPostingModel               `gorm:"foreignKey:JobPostingID;constraint:OnDelete:CASCADE"`
	JobSeeker    JobSeekerModel                `gorm:"foreignKey:JobSeekerID;constraint:OnDelete:CASCADE"`
}

func (JobApplicationModel) TableName() string { return "job_applications" }
