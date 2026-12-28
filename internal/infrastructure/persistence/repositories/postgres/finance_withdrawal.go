package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	"zedlancer/backend/internal/domain/enums"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func lockFinanceOwner(tx *gorm.DB, owner entities.FinanceOwner) error {
	table := "employers"
	if owner.Side == entities.FinanceSeeker {
		table = "job_seekers"
	}
	var row struct{ ID uint64 }
	return financeNotFound(tx.Table(table).Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Select("id").Take(&row, "id = ?", owner.ID).Error)
}

func activeDestinations(db *gorm.DB) *gorm.DB {
	return db.Model(&models.FinanceDestinationRow{}).Where("deleted_at IS NULL")
}

func ownerDestination(tx *gorm.DB, owner entities.FinanceOwner, id uint64) (*models.FinanceDestinationRow, error) {
	var row models.FinanceDestinationRow
	err := financeOwnerScope(activeDestinations(tx), owner).Take(&row, id).Error
	return &row, financeNotFound(err)
}

func (r *FinanceRepository) Destinations(ctx context.Context, owner entities.FinanceOwner) ([]entities.FinanceDestination, error) {
	items := []entities.FinanceDestination{}
	err := financeOwnerScope(activeDestinations(r.db.WithContext(ctx)), owner).
		Order("is_default DESC, id DESC").Find(&items).Error
	return items, err
}

func (r *FinanceRepository) AddDestination(ctx context.Context, owner entities.FinanceOwner, destination entities.FinanceDestination, makeDefault bool) (*entities.FinanceDestination, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockFinanceOwner(tx, owner); err != nil {
			return err
		}
		active := financeOwnerScope(activeDestinations(tx), owner)
		var total int64
		if err := active.Count(&total).Error; err != nil {
			return err
		}
		destination.IsDefault = makeDefault || total == 0
		if destination.IsDefault {
			if err := setFinanceDefault(tx, owner, 0); err != nil {
				return err
			}
		}
		row := models.FinanceDestinationRow{FinanceDestination: destination, Side: owner.Side, OwnerID: owner.ID}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		destination = row.FinanceDestination
		return nil
	})
	return &destination, err
}

func setFinanceDefault(tx *gorm.DB, owner entities.FinanceOwner, id uint64) error {
	if err := financeOwnerScope(activeDestinations(tx), owner).
		Where("is_default AND id <> ?", id).Update("is_default", false).Error; err != nil {
		return err
	}
	if id == 0 {
		return nil
	}
	return financeOwnerScope(activeDestinations(tx), owner).Where("id = ?", id).Update("is_default", true).Error
}

func (r *FinanceRepository) DefaultDestination(ctx context.Context, owner entities.FinanceOwner, id uint64) (*entities.FinanceDestination, error) {
	var destination *models.FinanceDestinationRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockFinanceOwner(tx, owner); err != nil {
			return err
		}
		var err error
		destination, err = ownerDestination(tx, owner, id)
		if err != nil {
			return err
		}
		destination.IsDefault = true
		return setFinanceDefault(tx, owner, id)
	})
	if err != nil {
		return nil, err
	}
	return &destination.FinanceDestination, nil
}

func (r *FinanceRepository) DeleteDestination(ctx context.Context, owner entities.FinanceOwner, id uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockFinanceOwner(tx, owner); err != nil {
			return err
		}
		row, err := ownerDestination(tx, owner, id)
		if err != nil {
			return err
		}
		var pending int64
		if err := tx.Model(&models.FinanceWithdrawalRow{}).Where("destination_id = ? AND status IN ?", id, []string{"requested", "processing"}).Count(&pending).Error; err != nil {
			return err
		}
		if pending != 0 {
			return domainerrors.ErrFinanceConflict
		}
		now := tx.NowFunc()
		row.DeletedAt, row.IsDefault = &now, false
		if err := tx.Save(row).Error; err != nil {
			return err
		}
		var replacement models.FinanceDestinationRow
		err = financeOwnerScope(activeDestinations(tx), owner).Order("is_default DESC, (verification_status = 'verified') DESC, id ASC").Take(&replacement).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil || replacement.IsDefault {
			return err
		}
		return setFinanceDefault(tx, owner, replacement.ID)
	})
}

func financeName(name string) string {
	name = strings.NewReplacer("ي", "ی", "ك", "ک", "‌", " ").Replace(name)
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

func financeIdentity(tx *gorm.DB, owner entities.FinanceOwner, holder string) error {
	if owner.Side == entities.FinanceEmployer {
		var approved bool
		err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM individual_employers WHERE employer_id = ? AND review_status = 'approved')
			OR EXISTS (SELECT 1 FROM legal_employers WHERE employer_id = ? AND review_status = 'approved')`, owner.ID, owner.ID).Row().Scan(&approved)
		if err != nil {
			return err
		}
		if !approved {
			return domainerrors.ErrFinanceIdentityRequired
		}
		return nil
	}
	var seeker models.JobSeekerModel
	if err := tx.Select("first_name", "last_name", "parent_id", "admin_approval_status").Take(&seeker, owner.ID).Error; err != nil {
		return err
	}
	if seeker.AdminApprovalStatus != enums.AdminReviewApproved {
		return domainerrors.ErrFinanceIdentityRequired
	}
	if financeName(holder) == financeName(seeker.FirstName+" "+seeker.LastName) {
		return nil
	}
	if seeker.ParentID == nil {
		return domainerrors.ErrFinanceIdentityRequired
	}
	var parent models.ParentModel
	err := tx.Select("first_name", "last_name", "admin_approval_status").Take(&parent, *seeker.ParentID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domainerrors.ErrFinanceIdentityRequired
	}
	if err != nil {
		return err
	}
	if parent.AdminApprovalStatus != enums.AdminReviewApproved || financeName(holder) != financeName(parent.FirstName+" "+parent.LastName) {
		return domainerrors.ErrFinanceIdentityRequired
	}
	return nil
}

func (r *FinanceRepository) Withdraw(ctx context.Context, owner entities.FinanceOwner, key string, input entities.FinanceWithdrawalInput) (*entities.FinanceWithdrawal, error) {
	var row models.FinanceWithdrawalRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockFinanceOwner(tx, owner); err != nil {
			return err
		}
		err := financeOwnerScope(tx, owner).Take(&row, "idempotency_key = ?", key).Error
		if err == nil {
			if row.AmountToman != input.AmountToman || row.DestinationID != input.DestinationID {
				return domainerrors.ErrFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		destination, err := ownerDestination(tx, owner, input.DestinationID)
		if err != nil {
			return err
		}
		if destination.VerificationStatus != "verified" || destination.VerificationReference == nil {
			return domainerrors.ErrFinanceDestinationUnverified
		}
		if err := financeIdentity(tx, owner, destination.HolderName); err != nil {
			return err
		}
		balance, err := financeDebit(tx, owner, input.AmountToman)
		if err != nil {
			return err
		}
		row = models.FinanceWithdrawalRow{Side: owner.Side, OwnerID: owner.ID, IdempotencyKey: key,
			FinanceWithdrawal: entities.FinanceWithdrawal{AmountToman: input.AmountToman, DestinationID: destination.ID,
				MaskedDestination: destination.MaskedNumber, BankName: destination.BankName, Status: "requested"}}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return financeEvent(tx, owner, withdrawalTransactionID(row.ID), models.FinanceLedgerRow{
			Kind: "withdrawal_reserve", Status: row.Status, AmountToman: row.AmountToman, BalanceAfterToman: &balance,
		})
	})
	return &row.FinanceWithdrawal, err
}

func withdrawalTransactionID(id uint64) string { return fmt.Sprintf("withdrawal:%d", id) }

func (r *FinanceRepository) Withdrawal(ctx context.Context, owner entities.FinanceOwner, id uint64) (*entities.FinanceWithdrawal, error) {
	var row models.FinanceWithdrawalRow
	err := financeOwnerScope(r.db.WithContext(ctx), owner).Take(&row, id).Error
	return &row.FinanceWithdrawal, financeNotFound(err)
}

func (r *FinanceRepository) Withdrawals(ctx context.Context, owner entities.FinanceOwner, limit, offset int) ([]entities.FinanceWithdrawal, error) {
	items := []entities.FinanceWithdrawal{}
	err := financeOwnerScope(r.db.WithContext(ctx).Model(&models.FinanceWithdrawalRow{}), owner).
		Order("id DESC").Limit(limit).Offset(offset).Find(&items).Error
	return items, err
}

func (r *FinanceRepository) CancelWithdrawal(ctx context.Context, owner entities.FinanceOwner, id uint64) (*entities.FinanceWithdrawal, error) {
	var row models.FinanceWithdrawalRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := financeOwnerScope(tx.Clauses(clause.Locking{Strength: "UPDATE"}), owner).Take(&row, id).Error; err != nil {
			return financeNotFound(err)
		}
		if row.Status == "cancelled" {
			return nil
		}
		if row.Status != "requested" {
			return domainerrors.ErrFinanceConflict
		}
		return updateFinanceWithdrawal(tx, &row, "owner", entities.FinanceWithdrawalDecision{Status: "cancelled"})
	})
	return &row.FinanceWithdrawal, err
}

func financeAdminFilter(query *gorm.DB, filters entities.FinanceAdminFilter, statusColumn string) *gorm.DB {
	if filters.Side != "" {
		query = query.Where("side = ?", filters.Side)
	}
	if filters.OwnerID != 0 {
		query = query.Where("owner_id = ?", filters.OwnerID)
	}
	if filters.Status != "" {
		query = query.Where(statusColumn+" = ?", filters.Status)
	}
	return query.Order("id DESC").Limit(filters.Limit).Offset(filters.Offset)
}

func (r *FinanceRepository) AdminDestinations(ctx context.Context, filters entities.FinanceAdminFilter) ([]entities.FinanceAdminDestination, error) {
	items := []entities.FinanceAdminDestination{}
	err := financeAdminFilter(activeDestinations(r.db.WithContext(ctx)), filters, "verification_status").Find(&items).Error
	return items, err
}

func (r *FinanceRepository) ReviewDestination(ctx context.Context, id uint64, admin string, input entities.FinanceDestinationDecision) (*entities.FinanceAdminDestination, error) {
	var row models.FinanceDestinationRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := activeDestinations(tx).Take(&row, id).Error; err != nil {
			return financeNotFound(err)
		}
		owner := entities.FinanceOwner{Side: row.Side, ID: row.OwnerID}
		if err := lockFinanceOwner(tx, owner); err != nil {
			return err
		}
		current, err := ownerDestination(tx, owner, id)
		if err != nil {
			return err
		}
		row = *current
		if row.VerificationStatus != "pending" {
			reference := ""
			if row.VerificationReference != nil {
				reference = *row.VerificationReference
			}
			if row.VerificationStatus == input.Status && row.ReviewReason == input.Reason && reference == input.VerificationReference {
				return nil
			}
			return domainerrors.ErrFinanceConflict
		}
		if input.Status == "verified" {
			if err := financeIdentity(tx, owner, row.HolderName); err != nil {
				return err
			}
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 2))", input.VerificationReference).Error; err != nil {
				return err
			}
			var used int64
			if err := tx.Model(&models.FinanceDestinationRow{}).Where("verification_reference = ?", input.VerificationReference).Count(&used).Error; err != nil {
				return err
			}
			if used != 0 {
				return domainerrors.ErrFinanceConflict
			}
			row.VerificationReference = &input.VerificationReference
		}
		now := tx.NowFunc()
		row.VerificationStatus, row.ReviewedAt, row.ReviewedBy, row.ReviewReason = input.Status, &now, admin, input.Reason
		return tx.Save(&row).Error
	})
	return &entities.FinanceAdminDestination{FinanceDestination: row.FinanceDestination, Side: row.Side, OwnerID: row.OwnerID,
		VerificationReference: row.VerificationReference}, err
}

func (r *FinanceRepository) AdminWithdrawals(ctx context.Context, filters entities.FinanceAdminFilter) ([]entities.FinanceAdminWithdrawal, error) {
	items := []entities.FinanceAdminWithdrawal{}
	err := financeAdminFilter(r.db.WithContext(ctx).Model(&models.FinanceWithdrawalRow{}), filters, "status").Find(&items).Error
	return items, err
}

func (r *FinanceRepository) DecideWithdrawal(ctx context.Context, id uint64, admin string, input entities.FinanceWithdrawalDecision) (*entities.FinanceAdminWithdrawal, error) {
	var row models.FinanceWithdrawalRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, id).Error; err != nil {
			return financeNotFound(err)
		}
		if row.Status == input.Status {
			var event models.FinanceLedgerRow
			err := tx.Take(&event, "transaction_id = ? AND status = ?", withdrawalTransactionID(id), input.Status).Error
			if err != nil {
				return err
			}
			if event.Reference == input.Reference && event.Reason == input.Reason {
				return nil
			}
			return domainerrors.ErrFinanceConflict
		}
		allowed := map[string]string{
			"processing": "requested", "rejected": "requested",
			"paid": "processing", "failed": "processing", "reversed": "paid",
		}
		if allowed[input.Status] != row.Status {
			return domainerrors.ErrFinanceConflict
		}
		if input.Status == "paid" || input.Status == "reversed" {
			if err := claimBankReference(tx, input.Reference); err != nil {
				return err
			}
		}
		return updateFinanceWithdrawal(tx, &row, admin, input)
	})
	return &entities.FinanceAdminWithdrawal{FinanceWithdrawal: row.FinanceWithdrawal, Side: row.Side, OwnerID: row.OwnerID}, err
}

func claimBankReference(tx *gorm.DB, reference string) error {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 1))", reference).Error; err != nil {
		return err
	}
	var inUse bool
	if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM finance_ledger WHERE reference = ? AND kind IN ('withdrawal_paid', 'withdrawal_reversed', 'top_up_refunded'))
		OR EXISTS (SELECT 1 FROM agreement_transfers WHERE destination = 'external' AND reference = ?)`, reference, reference).
		Row().Scan(&inUse); err != nil {
		return err
	}
	if inUse {
		return domainerrors.ErrFinanceConflict
	}
	return nil
}

func updateFinanceWithdrawal(tx *gorm.DB, row *models.FinanceWithdrawalRow, admin string, input entities.FinanceWithdrawalDecision) error {
	owner := entities.FinanceOwner{Side: row.Side, ID: row.OwnerID}
	event := models.FinanceLedgerRow{Kind: "withdrawal_" + input.Status, Status: input.Status,
		AmountToman: row.AmountToman, RecordedBy: admin, Reference: input.Reference, Reason: input.Reason}
	row.Status = input.Status
	now := tx.NowFunc()
	switch input.Status {
	case "cancelled", "rejected", "failed", "reversed":
		balance, err := financeCredit(tx, owner, row.AmountToman)
		if err != nil {
			return err
		}
		event.BalanceAfterToman = &balance
		row.SettledAt, row.FailureReason = &now, input.Reason
	case "paid":
		row.SettledAt, row.Reference, row.BankReference = &now, &input.Reference, &input.Reference
	}
	if err := financeEvent(tx, owner, withdrawalTransactionID(row.ID), event); err != nil {
		return err
	}
	return tx.Save(row).Error
}
