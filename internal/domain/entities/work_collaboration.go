package entities

import (
	"slices"
	"time"
)

const (
	AwaitingWorkTerms         WorkAgreementStatus = "awaiting_work_terms"
	AwaitingWorkTermsApproval WorkAgreementStatus = "awaiting_work_terms_approval"
	AwaitingWorkPlan          WorkAgreementStatus = "awaiting_work_delivery_plan"
	AwaitingWorkPlanReview    WorkAgreementStatus = "awaiting_work_delivery_plan_review"
	AwaitingWorkFinalApproval WorkAgreementStatus = "awaiting_work_final_approval"
	AwaitingWorkFunding       WorkAgreementStatus = "awaiting_work_funding"
)

type AgreementListScope uint8

const (
	AllAgreements AgreementListScope = iota
	WorkNegotiations
	WorkCollaborations
)

func WorkCollaborationStatuses() []WorkAgreementStatus {
	return []WorkAgreementStatus{AwaitingWorkFunding, AgreementScheduled, AgreementInProgress, AgreementCompleted}
}

func (a WorkAgreement) HasWorkCollaboration() bool {
	return a.VersionedWork && slices.Contains(WorkCollaborationStatuses(), a.Status)
}

type WorkReleaseMode string

const (
	WorkReleasePerVersion WorkReleaseMode = "per_version"
	WorkReleaseAtEnd      WorkReleaseMode = "end"
)

func (mode WorkReleaseMode) Valid() bool {
	return mode == "" || mode == WorkReleasePerVersion || mode == WorkReleaseAtEnd
}

func (mode WorkReleaseMode) OrDefault() WorkReleaseMode {
	if mode == "" {
		return WorkReleasePerVersion
	}
	return mode
}

type WorkTerms struct {
	AmountToman            int64           `json:"amount_toman" binding:"required,gt=0"`
	StartDate              string          `json:"start_date" binding:"required,datetime=2006-01-02" format:"date"`
	DeliveryDeadline       string          `json:"delivery_deadline" binding:"required,datetime=2006-01-02" format:"date"`
	ReleaseMode            WorkReleaseMode `json:"release_mode" binding:"omitempty,oneof=per_version end" enums:"per_version,end"`
	RequiresParentApproval bool            `json:"requires_parent_approval"`
}

type WorkVersionInput struct {
	Title              string `json:"title" binding:"required,max=200"`
	Description        string `json:"description" binding:"required,max=5000"`
	AcceptanceCriteria string `json:"acceptance_criteria,omitempty" binding:"max=5000"`
	DeliveryDate       string `json:"delivery_date" binding:"required,datetime=2006-01-02" format:"date"`
	PaymentPercent     int    `json:"payment_percent" binding:"min=0,max=100"`
}

type WorkPlanInput struct {
	// BaseRevision is zero when submitting the first plan.
	BaseRevision int                   `json:"base_revision" binding:"min=0"`
	Versions     []WorkVersionInput    `json:"versions" binding:"required,min=1,dive"`
	PostingTerms *WorkPlanPostingTerms `json:"posting_terms,omitempty"`
}

type WorkPlanPostingTerms struct {
	AmountToman      *int64           `json:"amount_toman,omitempty" binding:"omitempty,gt=0"`
	StartDate        *string          `json:"start_date,omitempty" binding:"omitempty,datetime=2006-01-02" format:"date"`
	DeliveryDeadline *string          `json:"delivery_deadline,omitempty" binding:"omitempty,datetime=2006-01-02" format:"date"`
	ReleaseMode      *WorkReleaseMode `json:"release_mode,omitempty" binding:"omitempty,oneof=per_version end" enums:"per_version,end"`
	ExpectedOutput   *string          `json:"expected_output,omitempty" binding:"omitempty,max=5000"`
	DeliveryFormat   *string          `json:"delivery_format,omitempty" binding:"omitempty,max=1000"`
}

type WorkVersionComment struct {
	Version int    `json:"version" binding:"required,min=1"`
	Comment string `json:"comment" binding:"required,max=2000"`
}

type WorkPlanReview struct {
	Revision int                  `json:"revision" binding:"required,min=1"`
	Decision string               `json:"decision" binding:"required,oneof=approve request_changes"`
	Version  int                  `json:"version,omitempty" binding:"min=0" minimum:"1"`
	Comments []WorkVersionComment `json:"comments,omitempty" binding:"dive"`
}

type WorkDeliveryPlan struct {
	Revision         int                  `json:"revision"`
	Versions         []WorkVersionInput   `json:"versions"`
	SubmittedAt      time.Time            `json:"submitted_at"`
	ReviewedAt       *time.Time           `json:"reviewed_at,omitempty"`
	Decision         string               `json:"decision,omitempty"`
	ApprovedVersions []int                `json:"approved_versions,omitempty"`
	Comments         []WorkVersionComment `json:"comments,omitempty"`
}

type WorkFinalApproval struct {
	Revision int  `json:"revision" binding:"required,min=1"`
	Accepted bool `json:"accepted" binding:"required"`
}

type WorkParentDecision struct {
	Revision int    `json:"revision" binding:"required,min=1"`
	Decision string `json:"decision" binding:"required,oneof=approve reject"`
}

type WorkSubmission struct {
	Attempt     int                   `json:"attempt"`
	Attachments []AgreementAttachment `json:"attachments"`
	SubmittedAt time.Time             `json:"submitted_at"`
	ReviewedAt  *time.Time            `json:"reviewed_at,omitempty"`
	Decision    string                `json:"decision,omitempty"`
	Comment     string                `json:"comment,omitempty"`
}

type WorkSubmissionReview struct {
	Decision string `json:"decision" binding:"required,oneof=approve request_correction"`
	Comment  string `json:"comment,omitempty" binding:"max=2000"`
}

type WorkVersionDelivery struct {
	Version       int              `json:"version"`
	Submissions   []WorkSubmission `json:"submissions"`
	ApprovedAt    *time.Time       `json:"approved_at,omitempty"`
	ReleasedToman int64            `json:"released_toman"`
}

type WorkRatingInput struct {
	Score   int    `json:"score" binding:"required,min=1,max=5"`
	Comment string `json:"comment,omitempty" binding:"max=2000"`
}

type WorkCollaboration struct {
	PostingPlan         bool                  `json:"posting_plan,omitempty"`
	ExpectedOutput      string                `json:"expected_output,omitempty"`
	DeliveryFormat      string                `json:"delivery_format,omitempty"`
	Terms               *WorkTerms            `json:"terms,omitempty"`
	TermsApprovedAt     *time.Time            `json:"terms_approved_at,omitempty"`
	DeliveryPlans       []WorkDeliveryPlan    `json:"delivery_plans"`
	EmployerApprovedAt  *time.Time            `json:"employer_approved_at,omitempty"`
	JobSeekerApprovedAt *time.Time            `json:"job_seeker_approved_at,omitempty"`
	ParentApprovedAt    *time.Time            `json:"parent_approved_at,omitempty"`
	Deliveries          []WorkVersionDelivery `json:"deliveries"`
	ReleasedToman       int64                 `json:"released_toman"`
	CompletedAt         *time.Time            `json:"completed_at,omitempty"`
	Ratings             []AgreementRating     `json:"ratings"`
}

type WorkCollaborationView struct {
	WorkCollaboration
	Stage                 string `json:"stage" enums:"terms,delivery_plan,final_approval,funding,delivery,completed,closed"`
	CurrentVersion        int    `json:"current_version,omitempty"`
	NextAttempt           int    `json:"next_attempt,omitempty"`
	WalletBalanceToman    *int64 `json:"wallet_balance_toman,omitempty"`
	FundingShortfallToman *int64 `json:"funding_shortfall_toman,omitempty"`
}

type WorkAction string

const (
	SubmitWorkTerms   WorkAction = "submit_terms"
	ApproveWorkTerms  WorkAction = "approve_terms"
	CancelWorkTerms   WorkAction = "cancel_terms"
	SubmitWorkPlan    WorkAction = "submit_delivery_plan"
	ReviewWorkPlan    WorkAction = "review_delivery_plan"
	ApproveWorkFinal  WorkAction = "approve_final"
	DecideWorkParent  WorkAction = "decide_parent_approval"
	FundWorkContract  WorkAction = "fund_contract"
	SubmitWorkVersion WorkAction = "submit_version"
	ReviewWorkVersion WorkAction = "review_version"
	RateWork          WorkAction = "rate_work"
)

type WorkActionInput struct {
	Terms            WorkTerms
	Plan             WorkPlanInput
	PlanReview       WorkPlanReview
	FinalApproval    WorkFinalApproval
	ParentDecision   WorkParentDecision
	Version          int
	Attempt          int
	Attachments      []JobPostingAttachment
	SubmissionReview WorkSubmissionReview
	Rating           WorkRatingInput
}
