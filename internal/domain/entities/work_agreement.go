package entities

import (
	"encoding/json"
	"time"

	"zedlancer/backend/internal/domain/enums"
)

type WorkAgreementStatus string

const (
	AwaitingSeekerApproval  WorkAgreementStatus = "awaiting_job_seeker_approval"
	AwaitingParentApproval  WorkAgreementStatus = "awaiting_parent_approval"
	AwaitingEmployerPayment WorkAgreementStatus = "awaiting_employer_payment"
	AgreementScheduled      WorkAgreementStatus = "scheduled"
	AgreementInProgress     WorkAgreementStatus = "in_progress"
	AgreementSeekerRejected WorkAgreementStatus = "job_seeker_rejected"
	AgreementParentRejected WorkAgreementStatus = "parent_rejected"
	AgreementCancelled      WorkAgreementStatus = "cancelled_by_employer"
	AgreementExpired        WorkAgreementStatus = "expired"
	AgreementCompleted      WorkAgreementStatus = "completed"
	AgreementEndedCancelled WorkAgreementStatus = "cancelled"
)

type AgreementActor struct {
	Role enums.AccountRole
	ID   uint64
}

type WorkAgreement struct {
	ID                     uint64              `json:"id"`
	JobApplicationID       uint64              `json:"job_application_id"`
	JobPostingID           uint64              `json:"job_posting_id"`
	EmployerID             uint64              `json:"employer_id"`
	JobSeekerID            uint64              `json:"job_seeker_id"`
	ParentID               *uint64             `json:"parent_id,omitempty"`
	RequiresParentApproval bool                `json:"requires_parent_approval"`
	Title                  string              `json:"title"`
	Description            string              `json:"description"`
	Terms                  json.RawMessage     `json:"terms" swaggertype:"object"`
	AmountToman            int64               `json:"amount_toman"`
	StartsAt               time.Time           `json:"starts_at" format:"date-time"`
	Status                 WorkAgreementStatus `json:"status" enums:"awaiting_job_seeker_approval,awaiting_parent_approval,awaiting_employer_payment,scheduled,in_progress,job_seeker_rejected,parent_rejected,cancelled_by_employer,expired,completed,cancelled"`
	Active                 bool                `json:"-"`
	Reason                 string              `json:"reason,omitempty"`
	FundedAt               *time.Time          `json:"funded_at,omitempty" format:"date-time"`
	PaymentStatus          WorkPaymentStatus   `json:"payment_status,omitempty"`
	HeldAmountToman        int64               `json:"held_amount_toman"`
	CreatedAt              time.Time           `json:"created_at"`
	UpdatedAt              time.Time           `json:"updated_at"`
}

func (a WorkAgreement) At(now time.Time) WorkAgreement {
	if now.Before(a.StartsAt) {
		return a
	}
	switch a.Status {
	case AgreementScheduled:
		a.Status = AgreementInProgress
	case AwaitingSeekerApproval, AwaitingParentApproval, AwaitingEmployerPayment:
		a.Status = AgreementExpired
	}
	return a
}

type WorkPaymentStatus string

const (
	PaymentPending        WorkPaymentStatus = "pending"
	PaymentFailed         WorkPaymentStatus = "failed"
	PaymentHeld           WorkPaymentStatus = "held"
	PaymentSimulated      WorkPaymentStatus = "simulated"
	PaymentReconciliation WorkPaymentStatus = "requires_reconciliation"
)

type WorkPayment struct {
	ID                  string            `json:"payment_id"`
	WorkAgreementID     uint64            `json:"contract_id"`
	ExpiresAt           time.Time         `json:"expires_at" format:"date-time"`
	IdempotencyKey      string            `json:"-"`
	AmountToman         int64             `json:"amount_toman"`
	Status              WorkPaymentStatus `json:"status" enums:"pending,failed,held,simulated,requires_reconciliation"`
	PaymentURL          string            `json:"payment_url,omitempty"`
	GatewayReference    *string           `json:"-"`
	VerifiedAmountToman *int64            `json:"verified_amount_toman,omitempty"`
	PaidAt              *time.Time        `json:"paid_at,omitempty"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}
