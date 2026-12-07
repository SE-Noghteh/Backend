package models

import (
	"time"

	"zedlancer/backend/internal/domain/entities"
)

type SkillPassportPortfolioRow struct {
	ID          uint64  `gorm:"primaryKey"`
	JobSeekerID uint64  `gorm:"not null;index;uniqueIndex:skill_passport_project"`
	ContractID  *uint64 `gorm:"uniqueIndex:skill_passport_project"`
	Title       string
	Description string
	Skills      []string                       `gorm:"serializer:json;type:jsonb"`
	File        *entities.JobPostingAttachment `gorm:"serializer:json;type:jsonb"`
	CreatedAt   time.Time
	JobSeeker   JobSeekerModel `gorm:"foreignKey:JobSeekerID;constraint:OnDelete:CASCADE"`
}

func (SkillPassportPortfolioRow) TableName() string { return "skill_passport_portfolio_items" }

func (r SkillPassportPortfolioRow) Record() entities.PassportPortfolioRecord {
	return entities.PassportPortfolioRecord{
		ID: r.ID, JobSeekerID: r.JobSeekerID, ContractID: r.ContractID, Title: r.Title,
		Description: r.Description, Skills: r.Skills, File: r.File, CreatedAt: r.CreatedAt,
	}
}
