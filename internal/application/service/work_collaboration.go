package service

import (
	"context"
	"fmt"
	"slices"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

func (s *WorkAgreementService) ReadWork(ctx context.Context, token string, role enums.AccountRole, id uint64) (*entities.WorkAgreement, error) {
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return nil, err
	}
	agreement, err := s.repository().Agreement(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if agreement.Work == nil {
		return nil, domainerrors.ErrAgreementNotFound
	}
	return agreement, nil
}

func (s *WorkAgreementService) ApplyWorkAction(ctx context.Context, token string, role enums.AccountRole, id uint64, action entities.WorkAction, input entities.WorkActionInput) (*entities.WorkAgreement, error) {
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return nil, err
	}
	if action == entities.TopUpWorkWallet && !workPaymentKey.MatchString(input.IdempotencyKey) {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	return s.repository().ApplyWorkAction(ctx, actor, id, action, input)
}

func (s *WorkAgreementService) SubmitWorkVersion(ctx context.Context, token string, id uint64, version, attempt int, files []ports.UploadFile) (*entities.WorkAgreement, error) {
	actor, err := s.actor(ctx, token, enums.RoleJobSeeker)
	if err != nil {
		return nil, err
	}
	repository := s.repository()
	agreement, err := repository.Agreement(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if agreement.Work == nil {
		return nil, domainerrors.ErrAgreementNotFound
	}
	if !slices.Contains(agreement.AllowedActions, string(entities.SubmitWorkVersion)) ||
		agreement.Work.CurrentVersion != version || agreement.Work.NextAttempt != attempt {
		return nil, domainerrors.ErrAgreementConflict
	}
	if len(files) == 0 {
		return nil, domainerrors.ErrInvalidJobApplication
	}
	validated, err := validateAttachments(s.attachments, files)
	if err != nil {
		return nil, err
	}
	attachments, keys, err := uploadAttachments(ctx, s.storage, fmt.Sprintf("contracts/%d/work/", id), validated)
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, keys)
		return nil, err
	}
	result, err := repository.ApplyWorkAction(ctx, actor, id, entities.SubmitWorkVersion,
		entities.WorkActionInput{Version: version, Attempt: attempt, Attachments: attachments})
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, keys)
		return nil, err
	}
	return result, nil
}

func (s *WorkAgreementService) WorkSubmissionAttachmentURL(ctx context.Context, token string, role enums.AccountRole, id uint64, version, attempt int, attachmentID uint64) (string, error) {
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return "", err
	}
	attachment, err := s.repository().WorkSubmissionAttachment(ctx, actor, id, version, attempt, attachmentID)
	if err != nil {
		return "", err
	}
	return employerDocumentURL(ctx, s.storage, &valueobjects.StoredObject{Key: attachment.Key})
}
