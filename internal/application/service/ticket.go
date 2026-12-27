package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

const MaxTicketMessageLength = 5000

type TicketService struct {
	repo    ports.TicketRepository
	auth    *WorkAgreementService
	storage ports.Storage
	media   ports.JobPostingAttachmentValidator
}

func NewTicketService(repo ports.TicketRepository, auth *WorkAgreementService, storage ports.Storage, media ports.JobPostingAttachmentValidator) *TicketService {
	return &TicketService{repo: repo, auth: auth, storage: storage, media: media}
}

func (s *TicketService) member(ctx context.Context, token string) (entities.AgreementActor, error) {
	return s.auth.actorForRoles(ctx, token, enums.RoleJobSeeker, enums.RoleIndividualEmployer)
}

func (s *TicketService) participant(ctx context.Context, token string) (entities.AgreementActor, error) {
	return s.auth.actorForRoles(ctx, token, enums.RoleJobSeeker, enums.RoleIndividualEmployer, enums.RoleAdmin)
}

func (s *TicketService) Categories(ctx context.Context, token string) ([]entities.TicketCategoryOption, error) {
	if _, err := s.member(ctx, token); err != nil {
		return nil, err
	}
	return entities.TicketCategories(), nil
}

func (s *TicketService) Options(ctx context.Context, token string, category entities.TicketCategory, limit, offset int) (*entities.TicketOptionsPage, error) {
	actor, err := s.member(ctx, token)
	if err != nil {
		return nil, err
	}
	if category.OpportunityType() == "" {
		return nil, domainerrors.ErrInvalidTicket
	}
	return s.repo.Options(ctx, actor, category.OpportunityType(), limit, offset)
}

func (s *TicketService) Create(ctx context.Context, token string, category entities.TicketCategory, ref entities.TicketReference, text string, files []ports.UploadFile) (*entities.TicketThread, error) {
	actor, err := s.member(ctx, token)
	if err != nil {
		return nil, err
	}
	if !category.Valid() {
		return nil, domainerrors.ErrInvalidTicket
	}
	if category.OpportunityType() != "" {
		if ref.ID == 0 || (ref.Kind != entities.TicketAgreement && ref.Kind != entities.TicketPosting) ||
			(ref.Kind == entities.TicketPosting && actor.Role == enums.RoleJobSeeker) {
			return nil, domainerrors.ErrTicketReference
		}
	} else if ref.ID != 0 || ref.Kind != "" {
		return nil, domainerrors.ErrTicketReference
	}
	text, err = validateTicketMessage(text)
	if err != nil {
		return nil, err
	}
	attachments, keys, err := s.upload(ctx, files)
	if err != nil {
		return nil, err
	}
	subject := []rune(strings.Join(strings.Fields(text), " "))
	ticket, err := s.repo.Create(ctx, actor, category, ref, string(subject[:min(120, len(subject))]), text, attachments)
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, keys)
	}
	return ticket, err
}

func (s *TicketService) List(ctx context.Context, token string, filter entities.TicketListFilter, admin bool) (*entities.TicketPage, error) {
	authenticate := s.member
	if admin {
		authenticate = func(ctx context.Context, token string) (entities.AgreementActor, error) {
			return s.auth.actor(ctx, token, enums.RoleAdmin)
		}
	}
	actor, err := authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if (filter.Category != "" && !filter.Category.Valid()) || (filter.Status != "" && !filter.Status.Valid()) {
		return nil, domainerrors.ErrInvalidTicket
	}
	return s.repo.List(ctx, actor, filter)
}

func (s *TicketService) Thread(ctx context.Context, token string, id, before uint64, limit int) (*entities.TicketThread, error) {
	actor, err := s.participant(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.repo.Thread(ctx, actor, id, before, limit)
}

func (s *TicketService) AddMessage(ctx context.Context, token string, id uint64, text string, files []ports.UploadFile) (*entities.TicketMessage, error) {
	actor, err := s.participant(ctx, token)
	if err != nil {
		return nil, err
	}
	text, err = validateTicketMessage(text)
	if err != nil {
		return nil, err
	}
	attachments, keys, err := s.upload(ctx, files)
	if err != nil {
		return nil, err
	}
	message, err := s.repo.AddMessage(ctx, actor, id, text, attachments)
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, keys)
	}
	return message, err
}

func (s *TicketService) SetStatus(ctx context.Context, token string, id uint64, status entities.TicketStatus) (*entities.Ticket, error) {
	if _, err := s.auth.actor(ctx, token, enums.RoleAdmin); err != nil {
		return nil, err
	}
	if status != entities.TicketClosed && status != entities.TicketOpen {
		return nil, domainerrors.ErrInvalidTicket
	}
	return s.repo.SetClosed(ctx, id, status == entities.TicketClosed)
}

func (s *TicketService) AttachmentURL(ctx context.Context, token string, id, messageID, attachmentID uint64) (string, error) {
	actor, err := s.participant(ctx, token)
	if err != nil {
		return "", err
	}
	attachment, err := s.repo.Attachment(ctx, actor, id, messageID, attachmentID)
	if err != nil {
		return "", err
	}
	return employerDocumentURL(ctx, s.storage, &valueobjects.StoredObject{Key: attachment.Key})
}

func validateTicketMessage(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > MaxTicketMessageLength || strings.ContainsRune(text, 0) {
		return "", domainerrors.ErrInvalidTicket
	}
	return text, nil
}

func (s *TicketService) upload(ctx context.Context, files []ports.UploadFile) ([]entities.JobPostingAttachment, []string, error) {
	validated, err := validateAttachments(s.media, files)
	if err != nil {
		return nil, nil, err
	}
	attachments, keys, err := uploadAttachments(ctx, s.storage, "tickets/", validated)
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, keys)
	}
	return attachments, keys, err
}
