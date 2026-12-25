package entities

import (
	"time"

	"zedlancer/backend/internal/domain/enums"
)

type TicketCategory string

const (
	TicketCollaboration TicketCategory = "collaboration"
	TicketInternship    TicketCategory = "internship"
	TicketAccount       TicketCategory = "account"
	TicketPostings      TicketCategory = "postings_and_applications"
	TicketWallet        TicketCategory = "wallet"
	TicketReport        TicketCategory = "report"
	TicketTechnical     TicketCategory = "technical"
	TicketOther         TicketCategory = "other"
)

type TicketCategoryOption struct {
	Code              TicketCategory `json:"code"`
	Title             string         `json:"title"`
	RequiresReference bool           `json:"requires_reference"`
}

func TicketCategories() []TicketCategoryOption {
	return []TicketCategoryOption{
		{TicketCollaboration, "همکاری", true},
		{TicketInternship, "کارآموزی", true},
		{TicketAccount, "حساب کاربری و احراز هویت", false},
		{TicketPostings, "آگهی و درخواست همکاری", false},
		{TicketWallet, "کیف پول و پرداخت", false},
		{TicketReport, "گزارش تخلف", false},
		{TicketTechnical, "مشکل فنی", false},
		{TicketOther, "سایر موارد", false},
	}
}

func (c TicketCategory) Valid() bool {
	for _, option := range TicketCategories() {
		if option.Code == c {
			return true
		}
	}
	return false
}

func (c TicketCategory) OpportunityType() JobPostingType {
	switch c {
	case TicketCollaboration:
		return WorkPosting
	case TicketInternship:
		return InternshipPosting
	default:
		return ""
	}
}

type TicketStatus string

const (
	TicketOpen     TicketStatus = "open"
	TicketAnswered TicketStatus = "answered"
	TicketClosed   TicketStatus = "closed"
)

func (s TicketStatus) Valid() bool {
	return s == TicketOpen || s == TicketAnswered || s == TicketClosed
}

type TicketReferenceKind string

const (
	TicketAgreement TicketReferenceKind = "agreement"
	TicketPosting   TicketReferenceKind = "posting"
)

type TicketReference struct {
	Kind TicketReferenceKind `json:"kind"`
	ID   uint64              `json:"id"`
}

type TicketReferenceOption struct {
	TicketReference
	Title  string `json:"title"`
	Status string `json:"status,omitempty"`
}

type Ticket struct {
	ID        uint64                 `json:"id"`
	OwnerID   uint64                 `json:"owner_id"`
	OwnerRole enums.AccountRole      `json:"owner_role"`
	Category  TicketCategory         `json:"category"`
	Subject   string                 `json:"subject"`
	Status    TicketStatus           `json:"status"`
	Reference *TicketReferenceOption `json:"reference,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
}

type TicketMessage struct {
	ID          uint64                `json:"id"`
	Sender      string                `json:"sender" enums:"user,admin"`
	Text        string                `json:"message"`
	Attachments []AgreementAttachment `json:"attachments,omitempty"`
	CreatedAt   time.Time             `json:"created_at"`
}

type TicketThread struct {
	Ticket       Ticket          `json:"ticket"`
	Messages     []TicketMessage `json:"messages"`
	NextBeforeID uint64          `json:"next_before_id,omitempty"`
}

type TicketPage struct {
	Tickets    []Ticket `json:"tickets"`
	NextOffset *int     `json:"next_offset,omitempty"`
}

type TicketOptionsPage struct {
	Options    []TicketReferenceOption `json:"options"`
	NextOffset *int                    `json:"next_offset,omitempty"`
}

type TicketListFilter struct {
	Category TicketCategory `form:"category"`
	Status   TicketStatus   `form:"status"`
	Limit    int            `form:"limit" binding:"omitempty,min=1,max=100"`
	Offset   int            `form:"offset" binding:"min=0"`
}
