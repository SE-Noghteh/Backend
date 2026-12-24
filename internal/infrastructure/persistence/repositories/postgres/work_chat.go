package postgres

import (
	"context"
	"errors"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func (r *WorkAgreementRepository) WorkChatMessages(ctx context.Context, actor entities.AgreementActor, id uint64, query entities.WorkChatQuery) (*entities.WorkChatPage, error) {
	if !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	db := r.db.WithContext(ctx)
	var agreement models.WorkAgreementRow
	if err := scopedVersionedWork(db, actor).Select("active").Take(&agreement, id).Error; err != nil {
		return nil, mapAgreementError(err)
	}
	page := &entities.WorkChatPage{CanSend: agreement.Active, Messages: []entities.WorkChatMessage{}}
	messages := db.Model(&models.WorkChatMessageRow{}).Select("id", "sender", "client_id", "text", "created_at").
		Where("contract_id = ?", id)
	if query.AfterID != nil {
		if !agreement.Active {
			return nil, domainerrors.ErrWorkChatClosed
		}
		if err := messages.Where("id > ?", *query.AfterID).Order("id ASC").Limit(query.Limit).Find(&page.Messages).Error; err != nil {
			return nil, err
		}
		return page, nil
	}
	if query.BeforeID != 0 {
		messages = messages.Where("id < ?", query.BeforeID)
	}
	if err := messages.Order("id DESC").Limit(query.Limit + 1).Find(&page.Messages).Error; err != nil {
		return nil, err
	}
	if len(page.Messages) > query.Limit {
		page.Messages = page.Messages[:query.Limit]
		page.NextBeforeID = page.Messages[len(page.Messages)-1].ID
	}
	slices.Reverse(page.Messages)
	return page, nil
}

func (r *WorkAgreementRepository) SaveWorkChatMessage(ctx context.Context, actor entities.AgreementActor, id uint64, clientID, text string) (*entities.WorkChatMessage, error) {
	if !agreementParty(actor) {
		return nil, domainerrors.ErrAgreementNotFound
	}
	var message models.WorkChatMessageRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize messages in cursor order and share the row lock with agreement closure.
		var agreement models.WorkAgreementRow
		if err := scopedVersionedWork(tx, actor).Select("active").
			Clauses(clause.Locking{Strength: "UPDATE"}).Take(&agreement, id).Error; err != nil {
			return err
		}
		if !agreement.Active {
			return domainerrors.ErrWorkChatClosed
		}
		sender := "job_seeker"
		if employerActor(actor) {
			sender = "employer"
		}
		err := tx.Take(&message, "contract_id = ? AND sender = ? AND client_id = ?", id, sender, clientID).Error
		if err == nil {
			if message.Text != text {
				return domainerrors.ErrWorkChatMessageConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		message = models.WorkChatMessageRow{ContractID: id, Sender: sender, ClientID: clientID, Text: text}
		return tx.Create(&message).Error
	})
	if err != nil {
		return nil, mapAgreementError(err)
	}
	return &entities.WorkChatMessage{
		ID: message.ID, Sender: message.Sender, ClientID: message.ClientID, Text: message.Text, CreatedAt: message.CreatedAt,
	}, nil
}
