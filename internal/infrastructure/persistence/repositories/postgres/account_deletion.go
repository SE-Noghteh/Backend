package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/domain/valueobjects"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type AccountDeletionRepository struct {
	db *gorm.DB
}

func NewAccountDeletionRepository(db *gorm.DB) *AccountDeletionRepository {
	return &AccountDeletionRepository{db: db}
}

// Parent connections and parent/employer password resets acquire the phone lock first.
func lockAccountPhone(ctx context.Context, db *gorm.DB, role enums.AccountRole, id uint64) error {
	table := signupTableFor(role)
	var phone string
	result := db.WithContext(ctx).Model(table.model).Where(table.idColumn+" = ?", id).Select("phone").Scan(&phone)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return domainerrors.ErrReviewNotFound
	}
	if role == enums.RoleParent {
		return NewParentRepository(db).LockPhone(ctx, phone)
	}
	return NewEmployerRepository(db).LockPhone(ctx, phone)
}

func (r *AccountDeletionRepository) LockAccount(ctx context.Context, role enums.AccountRole, id uint64) (*ports.AccountForDeletion, error) {
	if err := lockAccountPhone(ctx, r.db, role, id); err != nil {
		if errors.Is(err, domainerrors.ErrReviewNotFound) {
			return nil, nil
		}
		return nil, err
	}

	table := signupTableFor(role)
	_, documents := valueobjects.SignupFields(role)
	var row struct {
		Phone          string
		PasswordHash   string
		SessionVersion uint64
		Documents      []byte
	}
	result := r.db.WithContext(ctx).Model(table.model).
		Select("phone, password_hash, session_version, jsonb_build_array("+strings.Join(documents, ", ")+") AS documents").
		Where(table.idColumn+" = ? AND phone_verified_at > ?", id, time.Time{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).Limit(1).Find(&row)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}

	account := &ports.AccountForDeletion{Phone: row.Phone, PasswordHash: row.PasswordHash, SessionVersion: row.SessionVersion}
	var files []valueobjects.StoredObject
	if err := json.Unmarshal(row.Documents, &files); err != nil {
		return nil, err
	}
	for _, file := range files {
		if file.Key != "" {
			account.DocumentKeys = append(account.DocumentKeys, file.Key)
		}
	}
	return account, nil
}

func (r *AccountDeletionRepository) DeleteAccount(ctx context.Context, role enums.AccountRole, id uint64, phone string) ([]string, error) {
	var keys []string
	if role == enums.RoleJobSeeker {
		if err := r.clearSeekerWallet(ctx, id); err != nil {
			return nil, err
		}
		if err := NewPasswordResetRepository(r.db).Delete(ctx, role, phone); err != nil {
			return nil, err
		}
		repo := NewJobSeekerRepository(r.db)
		if err := repo.DeletePhoneChangeOTP(ctx, id); err != nil {
			return nil, err
		}
		if err := NewLoginAttemptRepository(r.db).DeleteLoginAttempt(ctx, phone); err != nil {
			return nil, err
		}
		return repo.Delete(ctx, id)
	}
	if role == enums.RoleIndividualEmployer || role == enums.RoleLegalEmployer {
		if err := r.clearEmployerWallet(ctx, id); err != nil {
			return nil, err
		}
		// Deleting postings also cascades to saved postings. Publication receipts stay available for accounting.
		db := r.db.WithContext(ctx)
		var postings []models.JobPostingModel
		if err := db.Select("id").Where("employer_id = ?", id).Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&postings).Error; err != nil {
			return nil, err
		}
		files, err := internshipFilesForPostings(db, db.Model(&models.JobPostingModel{}).Select("id").Where("employer_id = ?", id))
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			keys = append(keys, file.Key)
		}
		var removed []models.JobPostingModel
		if err := db.Where("employer_id = ?", id).
			Clauses(clause.Returning{Columns: []clause.Column{{Name: "attachments"}}}).Delete(&removed).Error; err != nil {
			return nil, agreementDeletionError(err)
		}
		for _, posting := range removed {
			for _, attachment := range posting.Attachments {
				keys = append(keys, attachment.Key)
			}
		}
	}
	return keys, r.deleteAccount(ctx, role, id, phone)
}

func (r *AccountDeletionRepository) clearEmployerWallet(ctx context.Context, id uint64) error {
	db := r.db.WithContext(ctx)
	// Lock the employer before checking its wallet to prevent a new wallet from being inserted during deletion.
	var account models.EmployerModel
	if err := db.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&account, id).Error; err != nil {
		return err
	}
	if err := ensureNoOutstandingFinance(db, entities.FinanceOwner{Side: entities.FinanceEmployer, ID: id}); err != nil {
		return err
	}
	balance, err := NewJobPostingRepository(r.db).WalletBalance(ctx, id, true)
	if err != nil {
		return err
	}
	if balance > 0 {
		return domainerrors.ErrEmployerWalletNotEmpty
	}
	return db.Delete(&models.EmployerWalletModel{}, "employer_id = ?", id).Error
}

func (r *AccountDeletionRepository) clearSeekerWallet(ctx context.Context, id uint64) error {
	db := r.db.WithContext(ctx)
	owner := entities.FinanceOwner{Side: entities.FinanceSeeker, ID: id}
	var seeker models.JobSeekerModel
	if err := db.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&seeker, id).Error; err != nil {
		return err
	}
	if err := ensureNoOutstandingFinance(db, owner); err != nil {
		return err
	}
	balance, err := financeBalance(db, owner)
	if err != nil {
		return err
	}
	if balance > 0 {
		return domainerrors.ErrFinanceAccountNotEmpty
	}
	return db.Delete(&models.JobSeekerWalletModel{}, "job_seeker_id = ?", id).Error
}

func ensureNoOutstandingFinance(db *gorm.DB, owner entities.FinanceOwner) error {
	var pending int64
	if err := financeOwnerScope(db.Model(&models.FinanceWithdrawalRow{}), owner).
		Where("status IN ('requested', 'processing')").Count(&pending).Error; err != nil {
		return err
	}
	if pending != 0 {
		return domainerrors.ErrFinanceAccountNotEmpty
	}
	if owner.Side == entities.FinanceEmployer {
		if err := db.Model(&models.FinanceTopUpRow{}).Where("employer_id = ? AND status IN ('pending', 'requires_reconciliation')", owner.ID).Count(&pending).Error; err != nil {
			return err
		}
		if pending != 0 {
			return domainerrors.ErrFinanceAccountNotEmpty
		}
	}
	return nil
}

func (r *AccountDeletionRepository) deleteAccount(ctx context.Context, role enums.AccountRole, id uint64, phone string) error {
	db := r.db.WithContext(ctx)
	if err := NewPasswordResetRepository(r.db).Delete(ctx, role, phone); err != nil {
		return err
	}

	switch role {
	case enums.RoleParent:
		if err := db.Model(&models.JobSeekerModel{}).Where("parent_id = ?", id).
			Updates(map[string]any{"parent_id": nil, "parent_relationship": ""}).Error; err != nil {
			return err
		}
		if err := db.Delete(&models.ParentConnectionRequestModel{}, "parent_id = ?", id).Error; err != nil {
			return err
		}
		if err := NewParentRepository(r.db).DeleteLoginAttempt(ctx, phone); err != nil {
			return err
		}
		return db.Delete(&models.ParentModel{}, id).Error
	default:
		if err := NewEmployerLoginAttemptRepository(r.db).DeleteLoginAttempt(ctx, phone); err != nil {
			return err
		}
		return db.Delete(&models.EmployerModel{}, id).Error
	}
}
