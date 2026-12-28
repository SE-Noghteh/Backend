package entities

import (
	"time"

	"zedlancer/backend/internal/domain/enums"
)

type InternshipDeadlineInput struct {
	// Omit to extend the entire internship.
	StageID          string `json:"stage_id,omitempty" binding:"max=64"`
	ProposedDeadline string `json:"proposed_deadline" binding:"required,datetime=2006-01-02" format:"date"`
	Reason           string `json:"reason" binding:"required,max=2000"`
}

type InternshipDeadlineDecision struct {
	Decision string `json:"decision" binding:"required,oneof=approve reject"`
	Reason   string `json:"reason,omitempty" binding:"max=2000"`
}

type InternshipDeadlineRequest struct {
	ID uint64 `json:"id"`
	InternshipDeadlineInput
	OldDeadline    string            `json:"old_deadline" format:"date"`
	RequestedBy    enums.AccountRole `json:"requested_by"`
	Status         string            `json:"status" enums:"pending,approved,rejected"`
	DecisionReason string            `json:"decision_reason,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	DecidedAt      *time.Time        `json:"decided_at,omitempty"`
}

type InternshipStageProgress struct {
	StageID           string `json:"stage_id"`
	Status            string `json:"status" enums:"locked,ready,awaiting_review,revision_requested,approved"`
	OriginalDeadline  string `json:"original_deadline" format:"date"`
	EffectiveDeadline string `json:"effective_deadline" format:"date"`
	DeadlineDeltaDays int    `json:"deadline_delta_days"`
	DueSoon           bool   `json:"due_soon"`
	DelayAttributedTo string `json:"delay_attributed_to,omitempty" enums:"intern,employer"`
}

type InternshipPartialCompletion struct {
	Reason             string    `json:"reason"`
	EarnedToman        int64     `json:"earned_toman"`
	RemainingHeldToman int64     `json:"remaining_held_toman"`
	ClosedAt           time.Time `json:"closed_at"`
}
