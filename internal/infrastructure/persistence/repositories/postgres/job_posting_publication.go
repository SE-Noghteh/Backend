package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func (r *JobPostingRepository) WalletBalance(ctx context.Context, employerID uint64, lock bool) (int64, error) {
	var wallet models.EmployerWalletModel
	query := r.db.WithContext(ctx).Select("balance_toman").Where("employer_id = ?", employerID)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := query.Take(&wallet).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return wallet.BalanceToman, err
}

func (r *JobPostingRepository) DebitWallet(ctx context.Context, employerID uint64, fee int64) (int64, error) {
	var balance int64
	err := r.db.WithContext(ctx).Raw(`
		UPDATE employer_wallets SET balance_toman = balance_toman - ?
		WHERE employer_id = ? AND balance_toman >= ?
		RETURNING balance_toman`, fee, employerID, fee).Row().Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, domainerrors.ErrInsufficientWalletBalance
	}
	return balance, err
}

func (r *JobPostingRepository) FindPublication(ctx context.Context, employerID uint64, key, requestHash string) (*entities.JobPostingPublication, error) {
	var receipt models.JobPostingPublicationModel
	err := r.db.WithContext(ctx).Where("employer_id = ? AND idempotency_key = ?", employerID, key).Take(&receipt).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if receipt.RequestHash != requestHash {
		return nil, domainerrors.ErrPublicationKeyConflict
	}
	return publicationReceipt(receipt), nil
}

func (r *JobPostingRepository) FindPublicationForPosting(ctx context.Context, employerID, postingID uint64) (*entities.JobPostingPublication, error) {
	var receipt models.JobPostingPublicationModel
	err := r.db.WithContext(ctx).Where("employer_id = ? AND job_posting_id = ?", employerID, postingID).Take(&receipt).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domainerrors.ErrJobPostingNotPublishable
	}
	if err != nil {
		return nil, err
	}
	return publicationReceipt(receipt), nil
}

func publicationReceipt(receipt models.JobPostingPublicationModel) *entities.JobPostingPublication {
	return &entities.JobPostingPublication{
		ID: receipt.JobPostingID, Status: "published", FeeToman: receipt.FeeToman,
		BalanceAfterToman: receipt.BalanceAfterToman, PublishedAt: receipt.PublishedAt,
	}
}

func (r *JobPostingRepository) RecordPublication(ctx context.Context, employerID uint64, title, key, requestHash string, publication *entities.JobPostingPublication) error {
	var idempotencyKey *string
	if key != "" {
		idempotencyKey = &key
	}
	db := r.db.WithContext(ctx)
	if err := db.Create(&models.JobPostingPublicationModel{
		JobPostingID: publication.ID, EmployerID: employerID, FeeToman: publication.FeeToman, Title: title,
		IdempotencyKey: idempotencyKey, RequestHash: requestHash,
		BalanceAfterToman: publication.BalanceAfterToman, PublishedAt: publication.PublishedAt,
	}).Error; err != nil {
		return err
	}
	owner := entities.FinanceOwner{Side: entities.FinanceEmployer, ID: employerID}
	return financeEvent(db, owner, contractFinanceID("publication", publication.ID), models.FinanceLedgerRow{
		Kind: "publication_fee", Status: "completed", AmountToman: publication.FeeToman,
		BalanceAfterToman: &publication.BalanceAfterToman, CreatedAt: publication.PublishedAt,
	})
}

func (r *JobPostingRepository) PublicationTime(ctx context.Context, deadline string) (time.Time, error) {
	var publishedAt time.Time
	err := r.db.WithContext(ctx).Raw("SELECT CURRENT_TIMESTAMP WHERE ? >= "+currentTehranDate, deadline).Row().Scan(&publishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, domainerrors.ErrJobPostingNotPublishable
	}
	return publishedAt, err
}
