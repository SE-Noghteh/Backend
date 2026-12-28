package postgres

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

type FinanceRepository struct{ db *gorm.DB }

func NewFinanceRepository(db *gorm.DB) *FinanceRepository { return &FinanceRepository{db: db} }

func financeOwnerScope(db *gorm.DB, owner entities.FinanceOwner) *gorm.DB {
	return db.Where("side = ? AND owner_id = ?", owner.Side, owner.ID)
}

func financeNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domainerrors.ErrFinanceNotFound
	}
	return err
}

func walletTable(owner entities.FinanceOwner) (string, string) {
	if owner.Side == entities.FinanceEmployer {
		return "employer_wallets", "employer_id"
	}
	return "job_seeker_wallets", "job_seeker_id"
}

func financeBalance(db *gorm.DB, owner entities.FinanceOwner) (int64, error) {
	table, column := walletTable(owner)
	var balance int64
	err := db.Table(table).Select("balance_toman").Where(column+" = ?", owner.ID).Row().Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return balance, err
}

func financeCredit(db *gorm.DB, owner entities.FinanceOwner, amount int64) (int64, error) {
	table, column := walletTable(owner)
	var balance int64
	err := db.Raw("INSERT INTO "+table+" ("+column+", balance_toman) VALUES (?, ?) "+
		"ON CONFLICT ("+column+") DO UPDATE SET balance_toman = "+table+".balance_toman + EXCLUDED.balance_toman "+
		"WHERE "+table+".balance_toman <= ? RETURNING balance_toman", owner.ID, amount, math.MaxInt64-amount).Row().Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, domainerrors.ErrFinanceConflict
	}
	return balance, err
}

func financeDebit(db *gorm.DB, owner entities.FinanceOwner, amount int64) (int64, error) {
	table, column := walletTable(owner)
	var balance int64
	err := db.Raw("UPDATE "+table+" SET balance_toman = balance_toman - ? WHERE "+column+
		" = ? AND balance_toman >= ? RETURNING balance_toman", amount, owner.ID, amount).Row().Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, domainerrors.ErrInsufficientWalletBalance
	}
	return balance, err
}

func financeEvent(db *gorm.DB, owner entities.FinanceOwner, transactionID string, event models.FinanceLedgerRow) error {
	event.Side, event.OwnerID, event.TransactionID = owner.Side, owner.ID, transactionID
	return db.Create(&event).Error
}

// Read each overview in one database snapshot, including its materialized spendable balance.
func (r *FinanceRepository) EmployerSummary(ctx context.Context, id uint64) (*entities.EmployerFinanceSummary, error) {
	var summary entities.EmployerFinanceSummary
	err := r.db.WithContext(ctx).Raw(`
		SELECT COALESCE((SELECT balance_toman FROM employer_wallets WHERE employer_id = @id), 0) AS available_toman,
			COALESCE((SELECT SUM(held_amount_toman) FROM work_agreements WHERE employer_id = @id), 0) AS held_toman,
			(SELECT COUNT(*) FROM work_agreements WHERE employer_id = @id AND held_amount_toman > 0) AS held_contract_count,
			COALESCE((SELECT SUM(amount_toman) FROM work_agreements WHERE employer_id = @id AND versioned_work AND funded_at IS NOT NULL), 0)
			+ COALESCE((SELECT SUM(p.amount_toman) FROM work_payments p JOIN work_agreements a ON a.id = p.work_agreement_id
				WHERE a.employer_id = @id AND p.status IN ('held', 'released')), 0) AS total_funded_toman,
			COALESCE((SELECT SUM((d->>'released_toman')::bigint) FROM work_collaborations c JOIN work_agreements a ON a.id = c.contract_id CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(c.state->'deliveries', 'null'), '[]')) d WHERE a.employer_id = @id), 0)
			+ COALESCE((SELECT SUM(t.seeker_amount_toman) FROM agreement_transfers t JOIN work_agreements a ON a.id = t.contract_id WHERE a.employer_id = @id), 0) AS released_toman,
			(SELECT COUNT(*) FROM work_agreements a WHERE a.employer_id = @id AND a.status = 'completed' AND (
				EXISTS (SELECT 1 FROM work_collaborations c WHERE c.contract_id = a.id AND (c.state->>'released_toman')::bigint > 0) OR
				EXISTS (SELECT 1 FROM agreement_transfers t WHERE t.contract_id = a.id AND t.seeker_amount_toman > 0)
			)) AS released_contract_count,
			COALESCE((SELECT SUM(t.employer_amount_toman) FROM agreement_transfers t JOIN work_agreements a ON a.id = t.contract_id WHERE a.employer_id = @id), 0) AS refunded_toman,
			(SELECT COUNT(*) FROM agreement_transfers t JOIN work_agreements a ON a.id = t.contract_id WHERE a.employer_id = @id AND t.employer_amount_toman > 0) AS refund_count,
			COALESCE((SELECT SUM(amount_toman) FROM finance_top_ups WHERE employer_id = @id AND status IN ('pending', 'requires_reconciliation')), 0) AS pending_top_up_toman,
			COALESCE((SELECT SUM(amount_toman) FROM finance_withdrawals WHERE side = 'employer' AND owner_id = @id AND status IN ('requested', 'processing')), 0) AS pending_withdrawal_toman
	`, sql.Named("id", id)).Scan(&summary).Error
	summary.PublicationFeeToman = entities.JobPostingPublicationFeeToman
	summary.TopUpPresetsToman = []int64{500_000, 1_000_000, 2_000_000, 5_000_000}
	return &summary, err
}

func (r *FinanceRepository) SeekerSummary(ctx context.Context, id uint64) (*entities.SeekerFinanceSummary, error) {
	var summary entities.SeekerFinanceSummary
	err := r.db.WithContext(ctx).Raw(`
		WITH pending AS (
			SELECT a.id, LEAST(a.held_amount_toman, COALESCE((
				SELECT SUM(CASE WHEN i.payable_toman IS NULL THEN i.amount_toman ELSE i.payable_toman END)
				FROM agreement_installments i LEFT JOIN agreement_workflows w ON w.contract_id = i.contract_id WHERE i.contract_id = a.id AND i.funding_status = 'held'
				AND i.payout_status IN ('pending', 'failed') AND i.payout_due_at <= CURRENT_TIMESTAMP
				AND (COALESCE(i.stage_id, '') = '' OR EXISTS (
					SELECT 1 FROM jsonb_array_elements(COALESCE(NULLIF(w.state->'deliveries', 'null'), '[]')) d
					WHERE d->>'stage_id' = i.stage_id AND d->>'decision' = 'approve'
				))
				AND (a.payment_mode <> 'end' OR w.state->'settlement' IS NOT NULL)
				AND COALESCE(w.state->'dispute'->>'status', '') <> 'under_review'
			), 0)) AS amount
			FROM work_agreements a WHERE a.job_seeker_id = @id AND a.held_amount_toman > 0
		)
		SELECT COALESCE((SELECT balance_toman FROM job_seeker_wallets WHERE job_seeker_id = @id), 0) AS available_to_withdraw_toman,
			COALESCE((SELECT SUM(held_amount_toman) FROM work_agreements WHERE job_seeker_id = @id), 0)
				- COALESCE((SELECT SUM(amount) FROM pending), 0) AS held_for_active_contracts_toman,
			COALESCE((SELECT SUM(amount) FROM pending), 0) AS pending_settlement_toman,
			COALESCE((SELECT SUM(amount_toman) FROM finance_withdrawals WHERE side = 'job_seeker' AND owner_id = @id AND status IN ('requested', 'processing')), 0) AS pending_withdrawal_toman,
			COALESCE((SELECT SUM((d->>'released_toman')::bigint) FROM work_collaborations c JOIN work_agreements a ON a.id = c.contract_id CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(c.state->'deliveries', 'null'), '[]')) d WHERE a.job_seeker_id = @id), 0)
			+ COALESCE((SELECT SUM(t.seeker_amount_toman) FROM agreement_transfers t JOIN work_agreements a ON a.id = t.contract_id WHERE a.job_seeker_id = @id), 0) AS earned_total_toman,
			COALESCE((SELECT SUM(amount_toman) FROM finance_withdrawals WHERE side = 'job_seeker' AND owner_id = @id AND status IN ('paid', 'completed')), 0) AS withdrawn_total_toman
	`, sql.Named("id", id)).Scan(&summary).Error
	return &summary, err
}
