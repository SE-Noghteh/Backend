package models

import "zedlancer/backend/internal/domain/entities"

type InternshipLearningRow struct {
	PostingID      uint64                      `gorm:"primaryKey;autoIncrement:false"`
	Posting        JobPostingModel             `gorm:"foreignKey:PostingID;constraint:OnDelete:CASCADE"`
	State          entities.InternshipLearning `gorm:"serializer:json;type:jsonb;not null"`
	StorageKeys    map[uint64]string           `gorm:"serializer:json;type:jsonb"`
	RetiredLessons map[string]bool             `gorm:"serializer:json;type:jsonb"`
	NextResourceID uint64
}

func (InternshipLearningRow) TableName() string { return "internship_learning" }

type InternshipCertificateRow struct {
	entities.InternshipCertificate
	Agreement WorkAgreementModel `gorm:"foreignKey:ContractID;constraint:OnDelete:RESTRICT"`
}

func (InternshipCertificateRow) TableName() string { return "internship_certificates" }
