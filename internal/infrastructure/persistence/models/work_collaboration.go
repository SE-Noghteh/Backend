package models

import "zedlancer/backend/internal/domain/entities"

type WorkCollaborationRow struct {
	ContractID uint64                                     `gorm:"primaryKey;autoIncrement:false"`
	Agreement  WorkAgreementModel                         `gorm:"foreignKey:ContractID;constraint:OnDelete:RESTRICT"`
	State      entities.WorkCollaboration                 `gorm:"serializer:json;type:jsonb;not null"`
	Files      map[string][]entities.JobPostingAttachment `gorm:"serializer:json;type:jsonb"`
	TopUps     map[string]int64                           `gorm:"serializer:json;type:jsonb"`
}

func (WorkCollaborationRow) TableName() string { return "work_collaborations" }

type JobSeekerWalletModel struct {
	JobSeekerID  uint64         `gorm:"primaryKey;autoIncrement:false"`
	JobSeeker    JobSeekerModel `gorm:"foreignKey:JobSeekerID;constraint:OnDelete:RESTRICT"`
	BalanceToman int64          `gorm:"not null;default:0;check:job_seeker_wallet_nonnegative,balance_toman >= 0"`
}

func (JobSeekerWalletModel) TableName() string { return "job_seeker_wallets" }
