package entities

import (
	"time"

	"zedlancer/backend/internal/domain/enums"
)

type AgreementTerms struct {
	AgreedHours      *int                  `json:"agreed_hours,omitempty" binding:"omitempty,min=1,max=100000"`
	AmountToman      *int64                `json:"amount_toman,omitempty" binding:"omitempty,min=0"`
	StartDate        string                `json:"start_date,omitempty" binding:"omitempty,datetime=2006-01-02"`
	DeliveryDeadline string                `json:"delivery_deadline,omitempty" binding:"omitempty,datetime=2006-01-02"`
	Description      *string               `json:"description,omitempty" binding:"omitempty,min=1,max=50000"`
	Deliverables     *[]string             `json:"deliverables,omitempty" binding:"omitempty,max=30,dive,required,max=200"`
	DurationMonths   int                   `json:"duration_months,omitempty" binding:"omitempty,min=1,max=24"`
	PaymentMode      InternshipPaymentMode `json:"payment_mode,omitempty" binding:"omitempty,oneof=unpaid monthly funded_monthly upfront end"`
}

type AgreementApproval struct {
	Role      enums.AccountRole `json:"role"`
	ActorID   uint64            `json:"actor_id"`
	Decision  string            `json:"decision"`
	Reason    string            `json:"reason,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
}

type AgreementVersion struct {
	Title      string              `json:"title,omitempty"`
	Internship *JobPostingDetails  `json:"internship_snapshot,omitempty"`
	SignedAt   *time.Time          `json:"signed_at,omitempty"`
	Approvals  []AgreementApproval `json:"approvals,omitempty"`
	ID         uint64              `json:"id"`
	Terms      AgreementTerms      `json:"terms"`
	CreatedAt  time.Time           `json:"created_at"`
}

type AgreementChangeRequest struct {
	Decisions          []AgreementApproval `json:"decisions,omitempty"`
	ID                 uint64              `json:"id"`
	VersionID          uint64              `json:"version_id"`
	ProposerID         uint64              `json:"proposer_id"`
	ProposedBy         enums.AccountRole   `json:"proposed_by"`
	FinancialReference string              `json:"financial_reference,omitempty"`
	PreviousTerms      AgreementTerms      `json:"previous_terms"`
	Terms              AgreementTerms      `json:"terms"`
	Reason             string              `json:"reason,omitempty"`
	Status             string              `json:"status"`
	CreatedAt          time.Time           `json:"created_at"`
	DecidedAt          *time.Time          `json:"decided_at,omitempty"`
}

type AgreementAttachment struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

type AgreementDelivery struct {
	StageID          string                `json:"stage_id,omitempty"`
	Attempt          int                   `json:"attempt,omitempty"`
	Attachments      []AgreementAttachment `json:"attachments,omitempty"`
	ID               uint64                `json:"id"`
	SubmittedBy      enums.AccountRole     `json:"submitted_by"`
	Channel          string                `json:"channel"`
	Description      string                `json:"description"`
	Links            []string              `json:"links,omitempty"`
	Files            []string              `json:"files,omitempty"`
	ReceivedOn       string                `json:"received_on,omitempty"`
	CreatedAt        time.Time             `json:"created_at"`
	Decision         string                `json:"decision,omitempty"`
	Comment          string                `json:"comment,omitempty"`
	RevisionDeadline *time.Time            `json:"revision_deadline,omitempty"`
	DecidedAt        *time.Time            `json:"decided_at,omitempty"`
}

type AgreementReport struct {
	ID          uint64            `json:"id"`
	ReportedBy  enums.AccountRole `json:"reported_by"`
	Subject     string            `json:"subject"`
	Description string            `json:"description"`
	Links       []string          `json:"links,omitempty"`
	Status      string            `json:"status"`
	CreatedAt   time.Time         `json:"created_at"`
}

type AgreementDispute struct {
	ID                  uint64            `json:"id"`
	OpenedBy            enums.AccountRole `json:"opened_by"`
	Reason              string            `json:"reason"`
	Status              string            `json:"status"`
	DeliveryID          uint64            `json:"delivery_id,omitempty"`
	Decision            string            `json:"decision,omitempty"`
	Comment             string            `json:"comment,omitempty"`
	SeekerAmountToman   int64             `json:"seeker_amount_toman"`
	EmployerAmountToman int64             `json:"employer_amount_toman"`
	DecidedBy           string            `json:"decided_by,omitempty"`
	CreatedAt           time.Time         `json:"created_at"`
	DecidedAt           *time.Time        `json:"decided_at,omitempty"`
}

type AgreementSettlement struct {
	Status              string     `json:"status"`
	Reference           string     `json:"reference,omitempty"`
	SeekerAmountToman   int64      `json:"seeker_amount_toman"`
	EmployerAmountToman int64      `json:"employer_amount_toman"`
	RecordedBy          string     `json:"recorded_by,omitempty"`
	RecordedAt          *time.Time `json:"recorded_at,omitempty"`
}

type AgreementRating struct {
	Role      enums.AccountRole `json:"role"`
	Score     int               `json:"score"`
	Comment   string            `json:"comment,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
}

type AgreementWorkflow struct {
	InternshipDeadlineRequests  []InternshipDeadlineRequest  `json:"internship_deadline_requests,omitempty"`
	InternshipPartialCompletion *InternshipPartialCompletion `json:"internship_partial_completion,omitempty"`
	InternshipLessonsRead       map[string]time.Time         `json:"internship_lessons_read,omitempty"`
	InternshipComments          []InternshipComment          `json:"internship_comments,omitempty"`
	InternshipActivities        []InternshipActivity         `json:"internship_activities,omitempty"`
	InternshipProgress          *InternshipProgress          `json:"internship_progress,omitempty"`
	Versions                    []AgreementVersion           `json:"versions"`
	Changes                     []AgreementChangeRequest     `json:"change_requests"`
	Deliveries                  []AgreementDelivery          `json:"deliveries"`
	Reports                     []AgreementReport            `json:"reports"`
	Dispute                     *AgreementDispute            `json:"dispute,omitempty"`
	Disputes                    []AgreementDispute           `json:"disputes,omitempty"`
	Settlement                  *AgreementSettlement         `json:"settlement,omitempty"`
	Ratings                     []AgreementRating            `json:"ratings"`
}

type InternshipProgress struct {
	Stages           []InternshipStageProgress `json:"stages,omitempty"`
	OriginalEndDate  string                    `json:"original_end_date,omitempty" format:"date"`
	EffectiveEndDate string                    `json:"effective_end_date,omitempty" format:"date"`
	CurrentStageID   string                    `json:"current_stage_id,omitempty"`
	ApprovedStages   int                       `json:"approved_stages"`
	TotalStages      int                       `json:"total_stages"`
	Percent          int                       `json:"percent"`
}

type InternshipPaymentMode string

const (
	InternshipUnpaid        InternshipPaymentMode = "unpaid"
	InternshipMonthly       InternshipPaymentMode = "monthly"
	InternshipFundedMonthly InternshipPaymentMode = "funded_monthly"
	InternshipUpfront       InternshipPaymentMode = "upfront"
	InternshipEnd           InternshipPaymentMode = "end"
	InternshipPerStage      InternshipPaymentMode = "per_stage"
)

type AgreementInstallment struct {
	// Present when only part of the funded installment was earned.
	PayableToman    *int64     `json:"payable_toman,omitempty"`
	StageID         string     `json:"stage_id,omitempty"`
	ID              uint64     `json:"id"`
	ContractID      uint64     `json:"contract_id"`
	Number          int        `json:"number"`
	AmountToman     int64      `json:"amount_toman"`
	DueAt           time.Time  `json:"due_at"`
	PayoutDueAt     time.Time  `json:"payout_due_at"`
	FundingStatus   string     `json:"funding_status"`
	PayoutStatus    string     `json:"payout_status"`
	FundedAt        *time.Time `json:"funded_at,omitempty"`
	PaidOutAt       *time.Time `json:"paid_out_at,omitempty"`
	PayoutReference string     `json:"payout_reference,omitempty"`
}

type AgreementPaymentSchedule struct {
	Mode         InternshipPaymentMode  `json:"mode"`
	Installments []AgreementInstallment `json:"installments"`
	TotalToman   int64                  `json:"total_toman"`
	FundedToman  int64                  `json:"funded_toman"`
	PaidOutToman int64                  `json:"paid_out_toman"`
}

type AgreementChangeInput struct {
	VersionID uint64         `json:"version_id" binding:"required"`
	Terms     AgreementTerms `json:"terms" binding:"required"`
	Reason    string         `json:"reason,omitempty" binding:"max=2000"`
}

type AgreementDecisionInput struct {
	Decision            string     `json:"decision" binding:"required,oneof=approve request_revision reject continue cancel resolve"`
	Comment             string     `json:"comment,omitempty" binding:"max=2000"`
	RevisionDeadline    *time.Time `json:"revision_deadline,omitempty"`
	SeekerAmountToman   int64      `json:"seeker_amount_toman,omitempty" binding:"min=0"`
	EmployerAmountToman int64      `json:"employer_amount_toman,omitempty" binding:"min=0"`
}

type AgreementDeliveryInput struct {
	StageID     string   `json:"stage_id,omitempty" binding:"max=64"`
	Channel     string   `json:"channel,omitempty" binding:"omitempty,oneof=platform onsite external"`
	Description string   `json:"description,omitempty" binding:"max=5000"`
	ReceivedOn  string   `json:"received_on,omitempty" binding:"omitempty,datetime=2006-01-02"`
	Links       []string `json:"links,omitempty" binding:"max=20,dive,max=2048,url"`
	Files       []string `json:"files,omitempty" binding:"max=20,dive,max=2048,url"`
}

type AgreementReportInput struct {
	Subject     string   `json:"subject" binding:"required,max=200"`
	Description string   `json:"description" binding:"required,max=5000"`
	Links       []string `json:"links,omitempty" binding:"max=20,dive,max=2048,url"`
}

type AgreementReasonInput struct {
	Reason string `json:"reason,omitempty" binding:"max=2000"`
}

type AgreementRatingInput struct {
	Score   int    `json:"score" binding:"required,min=1,max=5"`
	Comment string `json:"comment,omitempty" binding:"max=2000"`
}

type AgreementSettlementInput struct {
	Destination         string `json:"destination,omitempty" binding:"omitempty,oneof=external wallet" enums:"external,wallet"`
	Status              string `json:"status" binding:"required,oneof=completed failed"`
	Reference           string `json:"reference,omitempty" binding:"max=255"`
	InstallmentID       uint64 `json:"installment_id,omitempty"`
	ChangeRequestID     uint64 `json:"change_request_id,omitempty"`
	SeekerAmountToman   int64  `json:"seeker_amount_toman" binding:"min=0"`
	EmployerAmountToman int64  `json:"employer_amount_toman" binding:"min=0"`
}

// AgreementCommand carries the validated body and target of a workflow mutation.
type AgreementCommand struct {
	InternshipDeadline         *InternshipDeadlineInput
	InternshipDeadlineDecision *InternshipDeadlineDecision
	InternshipComment          *InternshipCommentInput
	InternshipRevision         *InternshipRevisionInput
	InternshipActivity         *InternshipActivityInput
	Signature                  *InternshipSignatureInput
	TargetID                   uint64
	Attachments                []JobPostingAttachment
	Change                     *AgreementChangeInput
	Decision                   *AgreementDecisionInput
	Delivery                   *AgreementDeliveryInput
	Report                     *AgreementReportInput
	Reason                     *AgreementReasonInput
	Rating                     *AgreementRatingInput
	Settlement                 *AgreementSettlementInput
}

type InternshipSignatureInput struct {
	VersionID uint64 `json:"version_id" binding:"required" example:"1"`
}

type AgreementOperation string

const (
	RequestInternshipDeadline   AgreementOperation = "request_internship_deadline"
	DecideInternshipDeadline    AgreementOperation = "decide_internship_deadline"
	CloseInternshipPartially    AgreementOperation = "close_internship_partially"
	CommentInternshipAgreement  AgreementOperation = "comment_internship"
	ReviseInternshipAgreement   AgreementOperation = "revise_internship"
	WithdrawInternshipAgreement AgreementOperation = "withdraw_internship"
	RecordInternshipActivity    AgreementOperation = "record_internship_activity"
	SignInternshipAgreement     AgreementOperation = "sign_internship"
	ProposeAgreementChange      AgreementOperation = "propose_change"
	DecideAgreementChange       AgreementOperation = "decide_change"
	SubmitAgreementDelivery     AgreementOperation = "submit_delivery"
	RecordAgreementReceipt      AgreementOperation = "record_receipt"
	DecideAgreementDelivery     AgreementOperation = "decide_delivery"
	CancelAgreementBySeeker     AgreementOperation = "cancel_by_job_seeker"
	ReportAgreementProblem      AgreementOperation = "report_problem"
	OpenAgreementDispute        AgreementOperation = "open_dispute"
	DecideAgreementDispute      AgreementOperation = "decide_dispute"
	RecordAgreementSettlement   AgreementOperation = "record_settlement"
	RateAgreement               AgreementOperation = "rate"
)
