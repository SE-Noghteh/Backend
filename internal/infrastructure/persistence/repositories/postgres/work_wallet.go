package postgres

import (
	"errors"
	"fmt"

	"gorm.io/gorm"

	"zedlancer/backend/internal/domain/entities"
	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/infrastructure/persistence/models"
)

func fundWork(tx *gorm.DB, row *models.WorkAgreementRow, flow *models.WorkCollaborationRow) error {
	state := &flow.State
	now := tx.NowFunc()
	row.Status = entities.AwaitingWorkFunding
	owner := entities.FinanceOwner{Side: entities.FinanceEmployer, ID: row.EmployerID}
	balance, err := financeDebit(tx, owner, row.AmountToman)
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
	if err := publishAgreedWorkPlan(tx, row, flow.PostingPlanBase); err != nil {
		return err
	}
	if err := selectAgreementApplicant(tx, row, now); err != nil {
		return err
	}
	return financeEvent(tx, owner, contractFinanceID("escrow", row.ID), models.FinanceLedgerRow{
		Kind: "escrow_reserve", Status: "held", AmountToman: row.AmountToman, BalanceAfterToman: &balance,
	})
}

func releaseWorkVersion(tx *gorm.DB, row *models.WorkAgreementRow, state *entities.WorkCollaboration, delivery *entities.WorkVersionDelivery) error {
	plan := state.DeliveryPlans[len(state.DeliveryPlans)-1]
	if state.Terms != nil && state.Terms.ReleaseMode == entities.WorkReleaseAtEnd && delivery.Version < len(plan.Versions) {
		return nil
	}
	cumulativePercent := 0
	for _, version := range plan.Versions[:delivery.Version] {
		cumulativePercent += version.PaymentPercent
	}
	cumulativeToman := percentageOfToman(row.AmountToman, cumulativePercent)
	amount := cumulativeToman - state.ReleasedToman
	if amount < 0 || amount > row.HeldAmountToman {
		return domainerrors.ErrAgreementConflict
	}
	if amount > 0 {
		owner := entities.FinanceOwner{Side: entities.FinanceSeeker, ID: row.JobSeekerID}
		balance, err := financeCredit(tx, owner, amount)
		if err != nil {
			return err
		}
		id := fmt.Sprintf("release:%d:%d", row.ID, delivery.Version)
		if err := financeEvent(tx, owner, id, models.FinanceLedgerRow{
			Kind: "escrow_release", Status: "completed", AmountToman: amount, BalanceAfterToman: &balance,
		}); err != nil {
			return err
		}
		employer := entities.FinanceOwner{Side: entities.FinanceEmployer, ID: row.EmployerID}
		if err := financeEvent(tx, employer, id, models.FinanceLedgerRow{
			Kind: "escrow_release", Status: "completed", AmountToman: amount,
		}); err != nil {
			return err
		}
	}
	delivery.ReleasedToman = amount
	state.ReleasedToman += amount
	row.HeldAmountToman -= amount
	return nil
}
