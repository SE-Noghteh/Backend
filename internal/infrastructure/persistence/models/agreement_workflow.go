package models

import (
	"time"

	"zedlancer/backend/internal/domain/entities"
)

type AgreementWorkflowRow struct {
	ContractID uint64                                     `gorm:"primaryKey;autoIncrement:false"`
	Files      map[uint64][]entities.JobPostingAttachment `gorm:"serializer:json;type:jsonb"`
	State      entities.AgreementWorkflow                 `gorm:"serializer:json;type:jsonb;not null"`
	Agreement  WorkAgreementModel                         `gorm:"foreignKey:ContractID;constraint:OnDelete:RESTRICT"`
}

func (AgreementWorkflowRow) TableName() string { return "agreement_workflows" }

type AgreementInstallmentRow struct {
	entities.AgreementInstallment
	Agreement WorkAgreementModel `gorm:"foreignKey:ContractID;constraint:OnDelete:RESTRICT"`
}

func (AgreementInstallmentRow) TableName() string { return "agreement_installments" }

type AgreementDisputeIndex struct {
	ID         uint64             `gorm:"primaryKey"`
	ContractID uint64             `gorm:"not null;index"`
	Agreement  WorkAgreementModel `gorm:"foreignKey:ContractID;constraint:OnDelete:RESTRICT"`
}

func (AgreementDisputeIndex) TableName() string { return "agreement_disputes" }

type AgreementTransferRow struct {
	Reference           string `gorm:"primaryKey;size:255"`
	Destination         string `gorm:"not null;default:external"`
	ContractID          uint64 `gorm:"not null;index"`
	RecordedBy          string
	Reason              string
	SeekerAmountToman   int64
	EmployerAmountToman int64
	CreatedAt           time.Time
	Agreement           WorkAgreementModel `gorm:"foreignKey:ContractID;constraint:OnDelete:RESTRICT"`
}

func (AgreementTransferRow) TableName() string { return "agreement_transfers" }
