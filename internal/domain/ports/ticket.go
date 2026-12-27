package ports

import (
	"context"

	"zedlancer/backend/internal/domain/entities"
)

type TicketRepository interface {
	Options(context.Context, entities.AgreementActor, entities.JobPostingType, int, int) (*entities.TicketOptionsPage, error)
	Create(context.Context, entities.AgreementActor, entities.TicketCategory, entities.TicketReference, string, string, []entities.JobPostingAttachment) (*entities.TicketThread, error)
	List(context.Context, entities.AgreementActor, entities.TicketListFilter) (*entities.TicketPage, error)
	Thread(context.Context, entities.AgreementActor, uint64, uint64, int) (*entities.TicketThread, error)
	AddMessage(context.Context, entities.AgreementActor, uint64, string, []entities.JobPostingAttachment) (*entities.TicketMessage, error)
	SetClosed(context.Context, uint64, bool) (*entities.Ticket, error)
	Attachment(context.Context, entities.AgreementActor, uint64, uint64, uint64) (*entities.JobPostingAttachment, error)
}
