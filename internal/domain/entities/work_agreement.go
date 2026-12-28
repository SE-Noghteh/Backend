package entities

import (
	"encoding/json"
	"time"

	"zedlancer/backend/internal/domain/enums"
)

type WorkAgreementStatus string

const (
	AwaitingSeekerApproval       WorkAgreementStatus = "awaiting_job_seeker_approval"
	AwaitingParentApproval       WorkAgreementStatus = "awaiting_parent_approval"
	AwaitingInternshipRevisions  WorkAgreementStatus = "awaiting_revisions"
	AwaitingInternshipSignatures WorkAgreementStatus = "awaiting_signatures"
	AwaitingEmployerPayment      WorkAgreementStatus = "awaiting_employer_payment"
	AgreementScheduled           WorkAgreementStatus = "scheduled"
	AgreementInProgress          WorkAgreementStatus = "in_progress"
	AgreementSeekerRejected      WorkAgreementStatus = "job_seeker_rejected"
	AgreementParentRejected      WorkAgreementStatus = "parent_rejected"
	AgreementCancelled           WorkAgreementStatus = "cancelled_by_employer"
	AgreementExpired             WorkAgreementStatus = "expired"
	AgreementCompleted           WorkAgreementStatus = "completed"
	AgreementEndedCancelled      WorkAgreementStatus = "cancelled"
	AgreementSeekerCancelled     WorkAgreementStatus = "cancelled_by_job_seeker"
)

type AgreementActor struct {
	Role     enums.AccountRole
	ID       uint64
	Username string
}

type WorkAgreement struct {
	ID                     uint64                    `json:"id"`
	JobApplicationID       uint64                    `json:"job_application_id"`
	JobPostingID           uint64                    `json:"job_posting_id"`
	EmployerID             uint64                    `json:"employer_id"`
	JobSeekerID            uint64                    `json:"job_seeker_id"`
	ParentID               *uint64                   `json:"parent_id,omitempty"`
	RequiresParentApproval bool                      `json:"requires_parent_approval"`
	Title                  string                    `json:"title"`
	Description            string                    `json:"description"`
	Terms                  json.RawMessage           `json:"terms" swaggertype:"object"`
	AmountToman            int64                     `json:"amount_toman"`
	StartsAt               time.Time                 `json:"starts_at" format:"date-time"`
	Status                 WorkAgreementStatus       `json:"status" enums:"awaiting_work_terms,awaiting_work_terms_approval,awaiting_work_delivery_plan,awaiting_work_delivery_plan_review,awaiting_work_final_approval,awaiting_work_funding,awaiting_job_seeker_approval,awaiting_parent_approval,awaiting_revisions,awaiting_signatures,awaiting_employer_payment,scheduled,in_progress,job_seeker_rejected,parent_rejected,cancelled_by_employer,expired,completed,cancelled,cancelled_by_job_seeker"`
	Active                 bool                      `json:"-"`
	Reason                 string                    `json:"reason,omitempty"`
	FundedAt               *time.Time                `json:"funded_at,omitempty" format:"date-time"`
	PaymentStatus          WorkPaymentStatus         `json:"payment_status,omitempty"`
	HeldAmountToman        int64                     `json:"held_amount_toman"`
	CreatedAt              time.Time                 `json:"created_at"`
	UpdatedAt              time.Time                 `json:"updated_at"`
	VersionedWork          bool                      `json:"versioned_work,omitempty"`
	Work                   *WorkCollaborationView    `json:"work,omitempty"`
	OpportunityType        JobPostingType            `json:"opportunity_type"`
	PaymentMode            InternshipPaymentMode     `json:"payment_mode,omitempty"`
	EndsAt                 *time.Time                `json:"ends_at,omitempty"`
	SeekerDecisionDeadline *time.Time                `json:"seeker_decision_deadline,omitempty"`
	ParentDecisionDeadline *time.Time                `json:"parent_decision_deadline,omitempty"`
	PaymentDeadline        *time.Time                `json:"payment_deadline,omitempty"`
	ActiveVersionID        uint64                    `json:"active_version_id"`
	AllowedActions         []string                  `json:"allowed_actions,omitempty"`
	Workflow               *AgreementWorkflow        `json:"workflow,omitempty"`
	PaymentSchedule        *AgreementPaymentSchedule `json:"payment_schedule,omitempty"`
	DeliveryStatus         string                    `json:"delivery_status,omitempty"`
	DeliveryDeadline       string                    `json:"delivery_deadline,omitempty"`
	RevisionDeadline       *time.Time                `json:"revision_deadline,omitempty"`
	SettlementStatus       string                    `json:"settlement_status,omitempty"`
	DisputeStatus          string                    `json:"dispute_status,omitempty"`
	DeliveryOverdue        bool                      `json:"delivery_overdue"`
}

var agreementTimeZone = func() *time.Location {
	location, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		panic(err)
	}
	return location
}()

func AgreementTimeZone() *time.Location {
	return agreementTimeZone
}

// ActivationCutoff is the exclusive cutoff for the initial approval and funding flow.
func (a WorkAgreement) ActivationCutoff() time.Time {
	var terms struct {
		ApplyDeadline string `json:"apply_deadline"`
	}
	localStart := a.StartsAt.In(agreementTimeZone)
	if json.Unmarshal(a.Terms, &terms) == nil && localStart.Format(time.DateOnly) == terms.ApplyDeadline {
		year, month, day := localStart.Date()
		return time.Date(year, month, day+1, 0, 0, 0, 0, agreementTimeZone)
	}
	return a.StartsAt
}

func (a WorkAgreement) At(now time.Time) WorkAgreement {
	if a.VersionedWork {
		if a.Status == AgreementScheduled && !now.Before(a.StartsAt) {
			a.Status = AgreementInProgress
		}
		return a
	}
	switch a.Status {
	case AgreementScheduled:
		if !now.Before(a.StartsAt) {
			a.Status = AgreementInProgress
		}
	case AwaitingSeekerApproval, AwaitingParentApproval, AwaitingInternshipRevisions, AwaitingInternshipSignatures, AwaitingEmployerPayment:
		cutoff := a.ActivationCutoff()
		if a.OpportunityType == InternshipPosting {
			var decisionDeadline *time.Time
			switch a.Status {
			case AwaitingSeekerApproval:
				decisionDeadline = a.SeekerDecisionDeadline
			case AwaitingParentApproval:
				decisionDeadline = a.ParentDecisionDeadline
			}
			if decisionDeadline != nil && decisionDeadline.Before(cutoff) {
				cutoff = *decisionDeadline
			}
		}
		if !now.Before(cutoff) {
			a.Status = AgreementExpired
		}
	}
	return a
}

type WorkPaymentStatus string

const (
	PaymentPending        WorkPaymentStatus = "pending"
	PaymentFailed         WorkPaymentStatus = "failed"
	PaymentHeld           WorkPaymentStatus = "held"
	PaymentReleased       WorkPaymentStatus = "released"
	PaymentSimulated      WorkPaymentStatus = "simulated"
	PaymentReconciliation WorkPaymentStatus = "requires_reconciliation"
)

type WorkPayment struct {
	ID                  string            `json:"payment_id"`
	ChangeRequestID     *uint64           `json:"change_request_id,omitempty"`
	InstallmentID       *uint64           `json:"installment_id,omitempty"`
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
