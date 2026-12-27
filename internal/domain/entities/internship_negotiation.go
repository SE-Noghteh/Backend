package entities

import (
	"encoding/json"
	"time"

	"zedlancer/backend/internal/domain/enums"
)

type InternshipCommentInput struct {
	VersionID uint64 `json:"version_id" binding:"required" example:"1"`
	FieldKey  string `json:"field_key" binding:"required,max=100" example:"total_stipend_toman"`
	StageID   string `json:"stage_id,omitempty" binding:"max=64"`
	Proposal  string `json:"proposal,omitempty" binding:"max=5000"`
	Reason    string `json:"reason" binding:"required,max=2000"`
}

type InternshipCommentResolution struct {
	ID       uint64 `json:"id" binding:"required"`
	Decision string `json:"decision" binding:"required,oneof=amended rejected"`
	Reason   string `json:"reason,omitempty" binding:"max=2000"`
}

type InternshipComment struct {
	ID uint64 `json:"id"`
	InternshipCommentInput
	PreviousValue json.RawMessage              `json:"previous_value" swaggertype:"object"`
	AuthorRole    enums.AccountRole            `json:"author_role"`
	AuthorID      uint64                       `json:"author_id"`
	CreatedAt     time.Time                    `json:"created_at"`
	Resolution    *InternshipCommentResolution `json:"resolution,omitempty"`
	ResolvedAt    *time.Time                   `json:"resolved_at,omitempty"`
}

type InternshipRevisionInput struct {
	VersionID   uint64                        `json:"version_id" binding:"required"`
	Title       string                        `json:"title" binding:"required"`
	Description string                        `json:"description" binding:"required"`
	Details     *JobPostingDetails            `json:"details" binding:"required"`
	Resolutions []InternshipCommentResolution `json:"resolutions" binding:"required,min=1,max=100,dive"`
}
