package service

import (
	"context"
	"fmt"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
)

func (s *WorkAgreementService) SubmitDelivery(ctx context.Context, token string, id uint64, op entities.AgreementOperation, input entities.AgreementDeliveryInput, files []ports.UploadFile) (*entities.AgreementDelivery, error) {
	role := enums.RoleJobSeeker
	if op == entities.RecordAgreementReceipt {
		role = enums.RoleIndividualEmployer
	}
	actor, err := s.actor(ctx, token, role)
	if err != nil {
		return nil, err
	}
	repository := s.repository()
	command := entities.AgreementCommand{Delivery: &input}
	var keys []string
	if len(files) > 0 {
		agreement, err := repository.Agreement(ctx, actor, id)
		if err != nil {
			return nil, err
		}
		allowed := false
		for _, action := range agreement.AllowedActions {
			if action == string(op) {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, domainerrors.ErrAgreementConflict
		}
		validated, err := validateAttachments(s.attachments, files)
		if err != nil {
			return nil, err
		}
		command.Attachments, keys, err = uploadAttachments(ctx, s.storage, fmt.Sprintf("contracts/%d/", id), validated)
		if err != nil {
			cleanupEmployerUploads(ctx, s.storage, keys)
			return nil, err
		}
	}
	result, err := repository.ApplyWorkflow(ctx, actor, id, op, command)
	if err != nil {
		cleanupEmployerUploads(ctx, s.storage, keys)
		return nil, err
	}
	return result.(*entities.AgreementDelivery), nil
}

func (s *WorkAgreementService) AgreementAttachmentURL(ctx context.Context, token string, id, deliveryID, attachmentID uint64) (string, error) {
	actor, err := s.contractActor(ctx, token)
	if err != nil {
		return "", err
	}
	attachment, err := s.repository().AgreementAttachment(ctx, actor, id, deliveryID, attachmentID)
	if err != nil {
		return "", err
	}
	return employerDocumentURL(ctx, s.storage, &valueobjects.StoredObject{Key: attachment.Key})
}
