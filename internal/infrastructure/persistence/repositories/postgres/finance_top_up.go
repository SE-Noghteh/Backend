package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func (r *FinanceRepository) CreditTopUp(ctx context.Context, employerID uint64, key string, input entities.FinanceTopUpInput) (*entities.FinanceTopUp, error) {
	owner := entities.FinanceOwner{Side: entities.FinanceEmployer, ID: employerID}
	var row models.FinanceTopUpRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockFinanceOwner(tx, owner); err != nil {
			return err
		}
		err := tx.Take(&row, "employer_id = ? AND idempotency_key = ?", employerID, key).Error
		if err == nil {
			if !row.Simulated || row.AmountToman != input.AmountToman {
				return domainerrors.ErrFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		balance, err := financeCredit(tx, owner, input.AmountToman)
		if err != nil {
			return err
		}
		now := tx.NowFunc()
		row = models.FinanceTopUpRow{
			FinanceTopUp: entities.FinanceTopUp{
				ID: "F-" + rand.Text(), Purpose: "wallet", AmountToman: input.AmountToman,
				Status: "completed", Simulated: true, BalanceAfterToman: &balance, PaidAt: &now,
			},
			EmployerID: employerID, IdempotencyKey: key,
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return financeEvent(tx, owner, row.ID, models.FinanceLedgerRow{
			Kind: "top_up_simulated", Status: row.Status, AmountToman: row.AmountToman, BalanceAfterToman: &balance,
		})
	})
	return &row.FinanceTopUp, err
}

func (r *FinanceRepository) TopUp(ctx context.Context, employerID uint64, id string) (*entities.FinanceTopUp, error) {
	var row models.FinanceTopUpRow
	err := r.db.WithContext(ctx).Take(&row, "id = ? AND employer_id = ?", id, employerID).Error
	return &row.FinanceTopUp, financeNotFound(err)
}

func (r *FinanceRepository) AdminTopUps(ctx context.Context, filters entities.FinanceAdminFilter) ([]entities.FinanceAdminTopUp, error) {
	query := r.db.WithContext(ctx).Model(&models.FinanceTopUpRow{})
	if filters.OwnerID != 0 {
		query = query.Where("employer_id = ?", filters.OwnerID)
	}
	if filters.Status != "" {
		query = query.Where("status = ?", filters.Status)
	}
	items := []entities.FinanceAdminTopUp{}
	err := query.Order("created_at DESC, id DESC").Limit(filters.Limit).Offset(filters.Offset).Find(&items).Error
	return items, err
}

func findFinanceContract(tx *gorm.DB, ownerID, id uint64, lock bool) (*models.WorkAgreementRow, error) {
	var row models.WorkAgreementRow
	query := tx.Where("employer_id = ? AND versioned_work AND opportunity_type = ?", ownerID, entities.WorkPosting)
	if err := query.Take(&row, id).Error; err != nil {
		return nil, financeNotFound(err)
	}
	if lock {
		locked, err := lockAgreement(tx, id)
		return locked, financeNotFound(err)
	}
	return &row, nil
}

func applyFinanceFunding(tx *gorm.DB, row *models.WorkAgreementRow) error {
	var flow models.WorkCollaborationRow
	if err := tx.Take(&flow, "contract_id = ?", row.ID).Error; err != nil {
		return err
	}
	if err := fundWork(tx, row, &flow); err != nil {
		return err
	}
	if err := tx.Save(&flow).Error; err != nil {
		return err
	}
	return tx.Save(row).Error
}

func (r *FinanceRepository) FundContract(ctx context.Context, employerID, id uint64) (*entities.FinanceFunding, error) {
	var result entities.FinanceFunding
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := findFinanceContract(tx, employerID, id, true)
		if err != nil {
			return err
		}
		if row.FundedAt == nil {
			if !row.Active || row.Status != entities.AwaitingWorkFunding {
				return domainerrors.ErrFinanceConflict
			}
			if err := applyFinanceFunding(tx, row); err != nil {
				return err
			}
		}
		balance, err := financeBalance(tx, entities.FinanceOwner{Side: entities.FinanceEmployer, ID: employerID})
		result = entities.FinanceFunding{ContractID: id, Status: "funded", AgreedTotalToman: row.AmountToman,
			WalletBalanceToman: balance, TopUpPath: entities.FinanceTopUpPath}
		if row.FundedAt == nil {
			result.Status, result.ShortfallToman = "unfunded", max(0, row.AmountToman-balance)
		}
		return err
	})
	return &result, err
}

func contractFinanceID(kind string, contractID uint64) string {
	return fmt.Sprintf("%s:%d", kind, contractID)
}

// Serialize verification for a provider reference across both finance and contract checkout tables.
func claimGatewayReference(tx *gorm.DB, reference, paymentID string) (bool, error) {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", reference).Error; err != nil {
		return false, err
	}
	var taken bool
	err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM work_payments WHERE gateway_reference = ? AND id <> ?)
		OR EXISTS (SELECT 1 FROM finance_top_ups WHERE gateway_reference = ? AND id <> ?)`,
		reference, paymentID, reference, paymentID).Row().Scan(&taken)
	return !taken, err
}
