package postgres

import (
	"errors"
	"math"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func fundWork(tx *gorm.DB, row *models.WorkAgreementRow, state *entities.WorkCollaboration) error {
	now := tx.NowFunc()
	row.Status = entities.AwaitingWorkFunding
	_, err := NewJobPostingRepository(tx).DebitWallet(tx.Statement.Context, row.EmployerID, row.AmountToman)
	if errors.Is(err, domainerrors.ErrInsufficientWalletBalance) {
		return nil
	}
	if err != nil {
		return err
	}
	row.Status = entities.AgreementInProgress
	if now.Before(row.StartsAt) {
		row.Status = entities.AgreementScheduled
	}
	row.FundedAt, row.HeldAmountToman = &now, row.AmountToman
	plan := state.DeliveryPlans[len(state.DeliveryPlans)-1]
	for i := range plan.Versions {
		state.Deliveries = append(state.Deliveries, entities.WorkVersionDelivery{
			Version: i + 1, Submissions: []entities.WorkSubmission{},
		})
	}
	return selectAgreementApplicant(tx, row, now)
}

func topUpWorkWallet(tx *gorm.DB, row *models.WorkAgreementRow, flow *models.WorkCollaborationRow, amount int64, key string) error {
	if amount < 0 || key == "" {
		return domainerrors.ErrInvalidJobApplication
	}
	if amount > 0 {
		// The upsert tests the current wallet balance while holding its write lock.
		result := tx.Exec(`
			INSERT INTO employer_wallets (employer_id, balance_toman) VALUES (?, ?)
			ON CONFLICT (employer_id) DO UPDATE SET balance_toman = employer_wallets.balance_toman + EXCLUDED.balance_toman
			WHERE employer_wallets.balance_toman < ?
			AND employer_wallets.balance_toman <= ?`, row.EmployerID, amount, row.AmountToman, math.MaxInt64-amount)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return domainerrors.ErrAgreementConflict
		}
	}
	if err := fundWork(tx, row, &flow.State); err != nil {
		return err
	}
	if amount == 0 && row.Status == entities.AwaitingWorkFunding {
		return nil
	}
	if flow.TopUps == nil {
		flow.TopUps = make(map[string]int64)
	}
	flow.TopUps[key] = amount
	return nil
}

func releaseWorkVersion(tx *gorm.DB, row *models.WorkAgreementRow, state *entities.WorkCollaboration, delivery *entities.WorkVersionDelivery) error {
	plan := state.DeliveryPlans[len(state.DeliveryPlans)-1]
	cumulativePercent := 0
	for _, version := range plan.Versions[:delivery.Version] {
		cumulativePercent += version.PaymentPercent
	}
	// Calculate the cumulative whole-toman target without overflowing the agreement amount.
	cumulativeToman := (row.AmountToman/100)*int64(cumulativePercent) + (row.AmountToman%100)*int64(cumulativePercent)/100
	amount := cumulativeToman - state.ReleasedToman
	if amount < 0 || amount > row.HeldAmountToman {
		return domainerrors.ErrAgreementConflict
	}
	if amount > 0 {
		result := tx.Exec(`
			INSERT INTO job_seeker_wallets (job_seeker_id, balance_toman) VALUES (?, ?)
			ON CONFLICT (job_seeker_id) DO UPDATE SET balance_toman = job_seeker_wallets.balance_toman + EXCLUDED.balance_toman
			WHERE job_seeker_wallets.balance_toman <= ?`, row.JobSeekerID, amount, math.MaxInt64-amount)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return domainerrors.ErrAgreementConflict
		}
	}
	delivery.ReleasedToman = amount
	state.ReleasedToman += amount
	row.HeldAmountToman -= amount
	return nil
}
