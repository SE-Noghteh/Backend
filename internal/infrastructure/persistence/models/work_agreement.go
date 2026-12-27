package models

import (
	"encoding/json"
	"time"

	"zedlancer/backend/internal/domain/entities"
)

type WorkAgreementRow struct {
	ID                     uint64  `gorm:"primaryKey"`
	JobApplicationID       uint64  `gorm:"not null;uniqueIndex"`
	JobPostingID           uint64  `gorm:"not null;index;uniqueIndex:one_active_agreement_per_work_posting,where:active AND opportunity_type <> 'internship'"`
	EmployerID             uint64  `gorm:"not null;index"`
	JobSeekerID            uint64  `gorm:"not null;index"`
	ParentID               *uint64 `gorm:"index"`
	RequiresParentApproval bool
	Title                  string
	Description            string
	Terms                  json.RawMessage `gorm:"type:jsonb;not null"`
	AmountToman            int64           `gorm:"not null;check:agreement_nonnegative_amount,amount_toman >= 0"`
	StartsAt               time.Time
	Status                 entities.WorkAgreementStatus
	Active                 bool `gorm:"not null"`
	Reason                 string
	FundedAt               *time.Time
	PaymentStatus          entities.WorkPaymentStatus `gorm:"-:migration;->"`
	HeldAmountToman        int64
	CreatedAt              time.Time
	UpdatedAt              time.Time
	VersionedWork          bool                            `gorm:"not null;default:false"`
	Work                   *entities.WorkCollaborationView `gorm:"-"`
	OpportunityType        entities.JobPostingType         `gorm:"not null;default:work"`
	PaymentMode            entities.InternshipPaymentMode
	EndsAt                 *time.Time
	SeekerDecisionDeadline *time.Time
	ParentDecisionDeadline *time.Time
	PaymentDeadline        *time.Time
	ActiveVersionID        uint64                             `gorm:"not null;default:1"`
	AllowedActions         []string                           `gorm:"-"`
	Workflow               *entities.AgreementWorkflow        `gorm:"-"`
	PaymentSchedule        *entities.AgreementPaymentSchedule `gorm:"-"`
	DeliveryStatus         string                             `gorm:"-"`
	DeliveryDeadline       string                             `gorm:"-"`
	RevisionDeadline       *time.Time                         `gorm:"-"`
	SettlementStatus       string                             `gorm:"-"`
	DisputeStatus          string                             `gorm:"-"`
	DeliveryOverdue        bool                               `gorm:"-"`
}

func (WorkAgreementRow) TableName() string { return "work_agreements" }

func (row *WorkAgreementRow) Entity() *entities.WorkAgreement {
	return (*entities.WorkAgreement)(row)
}

type WorkPaymentRow struct {
	ID                  string  `gorm:"primaryKey"`
	ChangeRequestID     *uint64 `gorm:"index"`
	InstallmentID       *uint64 `gorm:"index"`
	WorkAgreementID     uint64  `gorm:"not null;index;uniqueIndex:work_payment_key,priority:1"`
	ExpiresAt           time.Time
	IdempotencyKey      string `gorm:"not null;uniqueIndex:work_payment_key,priority:2"`
	AmountToman         int64
	Status              entities.WorkPaymentStatus
	PaymentURL          string
	GatewayReference    *string `gorm:"uniqueIndex"`
	VerifiedAmountToman *int64
	PaidAt              *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func (WorkPaymentRow) TableName() string { return "work_payments" }

func (row *WorkPaymentRow) Entity() *entities.WorkPayment {
	return (*entities.WorkPayment)(row)
}

type WorkAgreementModel struct {
	WorkAgreementRow
	Application JobApplicationModel `gorm:"foreignKey:JobApplicationID;constraint:OnDelete:RESTRICT"`
}

type WorkPaymentModel struct {
	WorkPaymentRow
	Agreement WorkAgreementModel `gorm:"foreignKey:WorkAgreementID;constraint:OnDelete:RESTRICT"`
}
