package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func (r *FinanceRepository) ReserveTopUp(ctx context.Context, employerID uint64, key string, input entities.FinanceTopUpInput) (*entities.FinanceTopUp, error) {
	owner := entities.FinanceOwner{Side: entities.FinanceEmployer, ID: employerID}
	var row models.FinanceTopUpRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockFinanceOwner(tx, owner); err != nil {
			return err
		}
		err := tx.Take(&row, "employer_id = ? AND idempotency_key = ?", employerID, key).Error
		if err == nil {
			if row.Purpose != input.Purpose || row.ContractID != nil && *row.ContractID != input.ContractID ||
				row.Purpose == "wallet" && row.AmountToman != input.AmountToman {
				return domainerrors.ErrFinanceConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		amount := input.AmountToman
		var contractID *uint64
		switch input.Purpose {
		case "publication", "contract":
			balance, err := financeBalance(tx, owner)
			if err != nil {
				return err
			}
			amount = entities.JobPostingPublicationFeeToman - balance
			if input.Purpose == "contract" {
				contract, err := findFinanceContract(tx, employerID, input.ContractID, false)
				if err != nil {
					return err
				}
				if !contract.Active || contract.Status != entities.AwaitingWorkFunding {
					return domainerrors.ErrFinanceConflict
				}
				amount = contract.AmountToman - balance
				contractID = &input.ContractID
			}
			if amount <= 0 {
				return domainerrors.ErrFinanceConflict
			}
		}

		where := tx.Model(&models.FinanceTopUpRow{}).
			Where("employer_id = ? AND purpose = ? AND status = 'pending' AND expires_at > ?", employerID, input.Purpose, tx.NowFunc())
		if input.Purpose == "contract" {
			where = where.Where("contract_id = ?", input.ContractID)
		}
		if input.Purpose != "wallet" {
			var pending int64
			if err := where.Count(&pending).Error; err != nil {
				return err
			}
			if pending > 0 {
				return domainerrors.ErrFinanceConflict
			}
		}
		row = models.FinanceTopUpRow{
			FinanceTopUp: entities.FinanceTopUp{
				ID: "F-" + rand.Text(), Purpose: input.Purpose, AmountToman: amount, ContractID: contractID,
				Status: "pending", ExpiresAt: tx.NowFunc().Add(ports.FinanceCheckoutLifetime),
			},
			EmployerID: employerID, IdempotencyKey: key,
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return financeEvent(tx, owner, row.ID, models.FinanceLedgerRow{Kind: "top_up_requested", Status: row.Status, AmountToman: amount})
	})
	return &row.FinanceTopUp, err
}

func (r *FinanceRepository) TopUp(ctx context.Context, employerID uint64, id string) (*entities.FinanceTopUp, error) {
	var row models.FinanceTopUpRow
	err := r.db.WithContext(ctx).Take(&row, "id = ? AND employer_id = ?", id, employerID).Error
	return &row.FinanceTopUp, financeNotFound(err)
}

func (r *FinanceRepository) CheckoutStatus(ctx context.Context, id string) (string, error) {
	var row models.FinanceTopUpRow
	err := r.db.WithContext(ctx).Select("status").Take(&row, "id = ?", id).Error
	return row.Status, financeNotFound(err)
}

func (r *FinanceRepository) SaveTopUpURL(ctx context.Context, id, url string) (*entities.FinanceTopUp, error) {
	var row models.FinanceTopUpRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, "id = ?", id).Error; err != nil {
			return err
		}
		if row.Status != "pending" || row.PaymentURL != "" {
			return nil
		}
		row.PaymentURL = url
		return tx.Save(&row).Error
	})
	return &row.FinanceTopUp, financeNotFound(err)
}

func (r *FinanceRepository) ConfirmTopUp(ctx context.Context, id string, verified ports.VerifiedWorkPayment, admin, reason string) (*entities.FinanceTopUp, error) {
	var row models.FinanceTopUpRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, "id = ?", id).Error; err != nil {
			return err
		}
		if row.Status == "paid" || row.Status == "refunded" || row.Status == verified.Status || verified.Status == "pending" {
			return nil
		}
		reconciling := row.Status == "requires_reconciliation"
		if reconciling && (admin == "" || verified.Status != "paid" || verified.AmountToman != row.AmountToman) {
			return nil
		}

		owner := entities.FinanceOwner{Side: entities.FinanceEmployer, ID: row.EmployerID}
		event := models.FinanceLedgerRow{Status: verified.Status, AmountToman: row.AmountToman, RecordedBy: admin, Reason: reason}
		row.Status = verified.Status
		row.PaymentURL = ""
		if verified.Status == "paid" {
			row.PaidAt, row.VerifiedAmountToman, row.Reference = &verified.PaidAt, &verified.AmountToman, &verified.Reference
			// Lock the contract before the wallet, as the normal funding flow does.
			var contract *models.WorkAgreementRow
			if row.ContractID != nil {
				var err error
				contract, err = findFinanceContract(tx, row.EmployerID, *row.ContractID, true)
				if err != nil && !errors.Is(err, domainerrors.ErrFinanceNotFound) {
					return err
				}
			}
			claim, err := claimGatewayReference(tx, verified.Reference, id)
			if err != nil {
				return err
			}
			if reconciling && !claim {
				return domainerrors.ErrFinanceConflict
			}
			if claim {
				row.GatewayReference = &verified.Reference
			}
			if !claim || verified.AmountToman != row.AmountToman || (admin == "" && !verified.PaidAt.Before(row.ExpiresAt)) {
				row.Status = "requires_reconciliation"
			} else {
				balance, err := financeCredit(tx, owner, row.AmountToman)
				if err != nil {
					return err
				}
				event.BalanceAfterToman = &balance
				if contract != nil && contract.Active && contract.Status == entities.AwaitingWorkFunding {
					err = tx.Transaction(func(funding *gorm.DB) error {
						return applyFinanceFunding(funding, contract)
					})
					// The confirmed payment remains available if a contract can no longer be started.
					if err != nil && !errors.Is(err, domainerrors.ErrAgreementConflict) && !errors.Is(err, domainerrors.ErrInternshipCapacity) {
						return err
					}
				}
			}
		}
		event.Kind, event.Status = "top_up_"+row.Status, row.Status
		if row.Reference != nil {
			event.Reference = *row.Reference
		}
		if err := financeEvent(tx, owner, row.ID, event); err != nil {
			return err
		}
		return tx.Save(&row).Error
	})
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

func (r *FinanceRepository) RecordTopUpRefund(ctx context.Context, id, admin string, input entities.FinanceTopUpDecision) (*entities.FinanceTopUp, error) {
	var row models.FinanceTopUpRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, "id = ?", id).Error; err != nil {
			return financeNotFound(err)
		}
		owner := entities.FinanceOwner{Side: entities.FinanceEmployer, ID: row.EmployerID}
		if row.Status == "refunded" {
			var event models.FinanceLedgerRow
			err := financeOwnerScope(tx, owner).Take(&event, "transaction_id = ? AND kind = ?", id, "top_up_refunded").Error
			if err != nil {
				return err
			}
			if event.Reference == input.Reference && event.Reason == input.Reason {
				return nil
			}
			return domainerrors.ErrFinanceConflict
		}
		if row.Status != "requires_reconciliation" || row.VerifiedAmountToman == nil {
			return domainerrors.ErrFinanceConflict
		}
		if err := claimBankReference(tx, input.Reference); err != nil {
			return err
		}
		row.Status = "refunded"
		if err := financeEvent(tx, owner, id, models.FinanceLedgerRow{Kind: "top_up_refunded", Status: row.Status,
			AmountToman: *row.VerifiedAmountToman, RecordedBy: admin, Reference: input.Reference, Reason: input.Reason}); err != nil {
			return err
		}
		return tx.Save(&row).Error
	})
	return &row.FinanceTopUp, err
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
	if err := fundWork(tx, row, &flow.State); err != nil {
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
